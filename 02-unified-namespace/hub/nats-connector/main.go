// nats-connector consumes Unified Namespace readings from the PLANT_HUB
// JetStream stream on the hub tier (the far end of the edge -> gateway ->
// hub sourcing chain) through a durable consumer, and writes each one into
// InfluxDB as a point. A message is acked only once InfluxDB has it.
//
// It knows nothing about tanks. The hierarchy comes from the subject:
//
//	mycompany.myplant.myarea.line1.tank01.level
//	enterprise.site.area.line.equipment.tag
//
// and the meaning (unit, range, equipment type) comes from the hub's copy of the
// catalog KV bucket (uns-meta), which it keeps in memory with a KV watch.
// New equipment shows up in InfluxDB, and so in Grafana, without any change
// here.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	influxdb2 "github.com/influxdata/influxdb-client-go/v2"
	"github.com/influxdata/influxdb-client-go/v2/api"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
)

// reading is the message payload published by the edge OPC UA connector.
type reading struct {
	Value     float64 `json:"value"`
	Timestamp string  `json:"timestamp"`
	Quality   string  `json:"quality"`
}

// meta is the part of a catalog entry this writer uses.
type meta struct {
	EquipmentType string `json:"equipment_type"`
	Unit          string `json:"unit"`
	Range         *struct {
		Low  float64 `json:"low"`
		High float64 `json:"high"`
	} `json:"eu_range"`
}

// catalog is the in-memory copy of the uns-meta bucket, by subject.
type catalog struct {
	mu      sync.RWMutex
	entries map[string]meta
}

func (c *catalog) get(subject string) meta {
	c.mu.RLock()
	defer c.mu.RUnlock()
	return c.entries[subject]
}

// measurement is the InfluxDB measurement every reading is written to.
var measurement = "uns"

func main() {
	natsURL := getenv("NATS_URL", "nats://nats-hub:4222")
	streamName := getenv("NATS_STREAM", "PLANT_HUB")
	consumerName := getenv("NATS_CONSUMER", "influxdb-writer")
	catalogBucket := getenv("NATS_CATALOG_BUCKET", "uns-meta")
	influxURL := getenv("INFLUX_URL", "http://influxdb:8086")
	influxToken := getenv("INFLUX_TOKEN", "")
	influxOrg := getenv("INFLUX_ORG", "plant-demo")
	influxBucket := getenv("INFLUX_BUCKET", "plant")
	measurement = getenv("INFLUX_MEASUREMENT", "uns")

	client := influxdb2.NewClient(influxURL, influxToken)
	defer client.Close()
	writeAPI := client.WriteAPIBlocking(influxOrg, influxBucket)

	nc := connectNATS(natsURL)
	defer nc.Close()

	js, err := jetstream.New(nc)
	if err != nil {
		log.Fatalf("jetstream init error: %v", err)
	}

	cat := watchCatalog(js, catalogBucket)
	cons := createConsumer(js, streamName, consumerName)

	cc, err := cons.Consume(func(msg jetstream.Msg) {
		handle(writeAPI, cat, msg)
	})
	if err != nil {
		log.Fatalf("consume error: %v", err)
	}
	defer cc.Stop()
	log.Printf("consuming %s/%s on %s, writing into influxdb bucket %q", streamName, consumerName, natsURL, influxBucket)

	select {}
}

// watchCatalog waits for the catalog bucket (created by nats-box-hub), loads
// every entry, and keeps the copy up to date in the background. It returns
// once the initial entries are loaded.
func watchCatalog(js jetstream.JetStream, bucket string) *catalog {
	cat := &catalog{entries: map[string]meta{}}
	var w jetstream.KeyWatcher
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		kv, err := js.KeyValue(ctx, bucket)
		cancel()
		if err == nil {
			w, err = kv.WatchAll(context.Background())
		}
		if err == nil {
			break
		}
		log.Printf("waiting for KV bucket %s: %v", bucket, err)
		time.Sleep(3 * time.Second)
	}

	loaded := make(chan struct{})
	go func() {
		initial := true
		for e := range w.Updates() {
			if e == nil { // end of the initial values
				if initial {
					initial = false
					close(loaded)
				}
				continue
			}
			cat.mu.Lock()
			if e.Operation() == jetstream.KeyValuePut {
				var m meta
				if err := json.Unmarshal(e.Value(), &m); err == nil {
					cat.entries[e.Key()] = m
				}
			} else {
				delete(cat.entries, e.Key())
			}
			n := len(cat.entries)
			cat.mu.Unlock()
			if !initial {
				op := "put"
				if e.Operation() != jetstream.KeyValuePut {
					op = "delete"
				}
				log.Printf("catalog %s %s (%d entries)", op, e.Key(), n)
			}
		}
	}()
	<-loaded
	cat.mu.RLock()
	log.Printf("catalog %s loaded: %d entries", bucket, len(cat.entries))
	cat.mu.RUnlock()
	return cat
}

// createConsumer waits for the stream (created by nats-box-hub) to exist,
// then creates or updates the durable pull consumer on it.
func createConsumer(js jetstream.JetStream, stream, name string) jetstream.Consumer {
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		cons, err := js.CreateOrUpdateConsumer(ctx, stream, jetstream.ConsumerConfig{
			Durable:       name,
			AckPolicy:     jetstream.AckExplicitPolicy,
			DeliverPolicy: jetstream.DeliverAllPolicy,
			AckWait:       30 * time.Second,
		})
		cancel()
		if err == nil {
			return cons
		}
		if errors.Is(err, jetstream.ErrStreamNotFound) {
			log.Printf("waiting for stream %s", stream)
		} else {
			log.Printf("consumer create error: %v", err)
		}
		time.Sleep(3 * time.Second)
	}
}

// levels names the subject tokens before <equipment>.<tag>.
var levels = []string{"enterprise", "site", "area", "line"}

func handle(writeAPI api.WriteAPIBlocking, cat *catalog, msg jetstream.Msg) {
	subject := msg.Subject()
	tokens := strings.Split(subject, ".")
	if len(tokens) < 3 {
		log.Printf("skipping %s: not <location>.<equipment>.<tag>", subject)
		msg.Term()
		return
	}
	var r reading
	if err := json.Unmarshal(msg.Data(), &r); err != nil {
		log.Printf("bad message on %s: %v", subject, err)
		msg.Term()
		return
	}

	ts := time.Now()
	if r.Timestamp != "" {
		if parsed, err := time.Parse(time.RFC3339Nano, r.Timestamp); err == nil {
			ts = parsed
		}
	}

	// Hierarchy from the subject...
	tags := map[string]string{
		"equipment": tokens[len(tokens)-2],
		"tag":       tokens[len(tokens)-1],
		"quality":   r.Quality,
	}
	for i, t := range tokens[:len(tokens)-2] {
		if i < len(levels) {
			tags[levels[i]] = t
		}
	}
	// ...and meaning from the catalog.
	m := cat.get(subject)
	if m.EquipmentType != "" {
		tags["equipment_type"] = m.EquipmentType
	}
	if m.Unit != "" {
		tags["unit"] = m.Unit
	}
	if m.Range != nil && m.Range.High > m.Range.Low {
		tags["eu_low"] = strconv.FormatFloat(m.Range.Low, 'f', -1, 64)
		tags["eu_high"] = strconv.FormatFloat(m.Range.High, 'f', -1, 64)
	}

	point := influxdb2.NewPoint(measurement, tags, map[string]interface{}{"value": r.Value}, ts)

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := writeAPI.WritePoint(ctx, point); err != nil {
		log.Printf("influxdb write error: %v", err)
		msg.NakWithDelay(5 * time.Second)
		return
	}
	msg.Ack()
	log.Printf("wrote %s=%v %s", subject, r.Value, m.Unit)
}

func connectNATS(url string) *nats.Conn {
	for {
		nc, err := nats.Connect(url, nats.Name("nats-connector"), nats.MaxReconnects(-1))
		if err == nil {
			log.Printf("connected to NATS at %s", url)
			return nc
		}
		log.Printf("waiting for NATS at %s: %v", url, err)
		time.Sleep(3 * time.Second)
	}
}

func getenv(key, fallback string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return fallback
}
