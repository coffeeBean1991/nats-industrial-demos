// opcua-connector (video 2) discovers equipment in an OPC UA server by its
// type, instead of reading a hand-written tag list, and publishes it into a
// Unified Namespace on NATS.
//
// For every object of a configured type (here TankType, from the
// urn:nats-industrial-demos:levelcontrol information model) it:
//
//   - builds subjects from the location in the config plus the names in the
//     model: <enterprise>.<site>.<area>.<line>.<equipment>.<tag>
//     e.g. mycompany.myplant.myarea.line1.tank01.level
//   - reads the metadata of each tag (units, range, state names, data type)
//     and writes it to the catalog KV bucket (uns-meta)
//   - subscribes to every tag and publishes each value change to JetStream
//
// It browses again every rescan_interval, so a new tank added in the PLC is
// picked up without a restart, and a removed one is dropped from the catalog.
//
// The current value of each tag (the uns-state KV bucket) is not written
// here: NATS fills that bucket from the stream by itself.
package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"os"
	"sort"
	"strings"
	"time"
	"unicode"

	"github.com/gopcua/opcua"
	"github.com/gopcua/opcua/id"
	"github.com/gopcua/opcua/ua"
	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"
	"gopkg.in/yaml.v3"
)

// ---------------------------------------------------------------- config

type config struct {
	OPCUA struct {
		Endpoint           string `yaml:"endpoint"`
		SecurityPolicy     string `yaml:"security_policy"` // None | Basic256Sha256 | ...
		SecurityMode       string `yaml:"security_mode"`   // None | Sign | SignAndEncrypt
		CertFile           string `yaml:"cert_file"`       // only for secure modes
		KeyFile            string `yaml:"key_file"`
		SamplingInterval   string `yaml:"sampling_interval"`
		PublishingInterval string `yaml:"publishing_interval"`
		// If no heartbeat (the server's clock) arrives for this long, the
		// session is treated as dead and rebuilt. Default 15s.
		Watchdog string `yaml:"watchdog"`
		// Where to start looking for equipment, and how deep. Default:
		// the Objects folder (i=85), 6 levels.
		BrowseRoot  string `yaml:"browse_root"`
		BrowseDepth int    `yaml:"browse_depth"`
		// How often to browse again for new or removed equipment.
		RescanInterval string `yaml:"rescan_interval"`
	} `yaml:"opcua"`

	// ISA-95 location of this edge. It is the start of every subject.
	Location struct {
		Enterprise string `yaml:"enterprise"`
		Site       string `yaml:"site"`
		Area       string `yaml:"area"`
		Line       string `yaml:"line"`
	} `yaml:"location"`

	// Object types to look for, by namespace URI and browse name.
	EquipmentTypes []equipmentType `yaml:"equipment_types"`

	NATS struct {
		URL           string `yaml:"url"`
		CatalogBucket string `yaml:"catalog_bucket"`
		LogValues     *bool  `yaml:"log_values"`
	} `yaml:"nats"`
}

type equipmentType struct {
	Namespace string `yaml:"namespace"`
	Type      string `yaml:"type"`
}

func loadConfig(path string) (*config, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var cfg config
	if err := yaml.Unmarshal([]byte(os.ExpandEnv(string(raw))), &cfg); err != nil {
		return nil, err
	}
	if cfg.OPCUA.Endpoint == "" || cfg.NATS.URL == "" {
		return nil, fmt.Errorf("opcua.endpoint and nats.url are required")
	}
	if len(cfg.EquipmentTypes) == 0 {
		return nil, fmt.Errorf("no equipment_types configured")
	}
	if len(locationTokens(&cfg)) == 0 {
		return nil, fmt.Errorf("location needs at least an enterprise")
	}
	if cfg.OPCUA.SecurityPolicy == "" {
		cfg.OPCUA.SecurityPolicy = "None"
	}
	if cfg.OPCUA.SecurityMode == "" {
		cfg.OPCUA.SecurityMode = "None"
	}
	if cfg.OPCUA.BrowseRoot == "" {
		cfg.OPCUA.BrowseRoot = "i=85" // Objects
	}
	if cfg.OPCUA.BrowseDepth <= 0 {
		cfg.OPCUA.BrowseDepth = 6
	}
	if cfg.NATS.CatalogBucket == "" {
		cfg.NATS.CatalogBucket = "uns-meta"
	}
	if cfg.NATS.LogValues == nil {
		t := true
		cfg.NATS.LogValues = &t
	}
	return &cfg, nil
}

// locationTokens returns the non-empty location levels as subject tokens.
func locationTokens(cfg *config) []string {
	var out []string
	for _, s := range []string{cfg.Location.Enterprise, cfg.Location.Site, cfg.Location.Area, cfg.Location.Line} {
		if t := token(s); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// ---------------------------------------------------------------- model

// equipment is one discovered instance, e.g. Tank01.
type equipment struct {
	Subject    string // mycompany.myplant.myarea.line1.tank01
	Token      string // tank01
	BrowseName string // Tank01
	NodeID     string
	Type       equipmentType
	Tags       []*tagInfo
}

// tagInfo is one member of an instance, e.g. Tank01.Level. Its JSON form
// is what goes into the catalog.
type tagInfo struct {
	Subject       string     `json:"subject"`
	Equipment     string     `json:"equipment"`
	EquipmentType string     `json:"equipment_type"`
	Tag           string     `json:"tag"`
	BrowseName    string     `json:"browse_name"`
	NodeID        string     `json:"node_id"`
	DataType      string     `json:"data_type"`
	VariableType  string     `json:"variable_type,omitempty"`
	Unit          string     `json:"unit,omitempty"`
	UnitID        int32      `json:"unit_id,omitempty"`
	UnitCode      string     `json:"unit_code,omitempty"`
	UnitNamespace string     `json:"unit_namespace,omitempty"`
	UnitName      string     `json:"unit_description,omitempty"`
	Range         *rangeInfo `json:"eu_range,omitempty"`
	TrueState     string     `json:"true_state,omitempty"`
	FalseState    string     `json:"false_state,omitempty"`
	Writable      bool       `json:"writable"`

	node *ua.NodeID
}

type rangeInfo struct {
	Low  float64 `json:"low"`
	High float64 `json:"high"`
}

// equipmentEntry is the catalog entry for an instance as a whole.
type equipmentEntry struct {
	Subject       string   `json:"subject"`
	Equipment     string   `json:"equipment"`
	BrowseName    string   `json:"browse_name"`
	EquipmentType string   `json:"equipment_type"`
	TypeNamespace string   `json:"type_namespace"`
	NodeID        string   `json:"node_id"`
	Tags          []string `json:"tags"`
}

// reading is the message payload. Units and ranges are not repeated in
// every message: consumers look them up once in the catalog.
type reading struct {
	Value     float64 `json:"value"`
	Timestamp string  `json:"timestamp"` // OPC UA source timestamp
	Quality   string  `json:"quality"`
}

// ---------------------------------------------------------------- main

func main() {
	cfgPath := getenv("CONFIG_FILE", "/etc/opcua-connector/config.yaml")
	cfg, err := loadConfig(cfgPath)
	if err != nil {
		log.Fatalf("config: %v", err)
	}
	sampling := mustDuration(cfg.OPCUA.SamplingInterval, 100*time.Millisecond)
	publishing := mustDuration(cfg.OPCUA.PublishingInterval, 500*time.Millisecond)
	watchdog := mustDuration(cfg.OPCUA.Watchdog, 15*time.Second)
	rescan := mustDuration(cfg.OPCUA.RescanInterval, 15*time.Second)

	nc := connectNATS(cfg.NATS.URL)
	defer nc.Close()
	js, err := jetstream.New(nc)
	if err != nil {
		log.Fatalf("jetstream init: %v", err)
	}
	catalog := openBucket(js, cfg.NATS.CatalogBucket)

	for _, t := range cfg.EquipmentTypes {
		log.Printf("looking for %s (%s) under %s -> %s.<equipment>.<tag>",
			t.Type, t.Namespace, cfg.OPCUA.BrowseRoot, strings.Join(locationTokens(cfg), "."))
	}
	for {
		s := &session{cfg: cfg, js: js, catalog: catalog,
			sampling: sampling, publishing: publishing, watchdog: watchdog, rescan: rescan}
		if err := s.run(); err != nil {
			log.Printf("opcua session ended: %v - reconnecting in 5s", err)
			time.Sleep(5 * time.Second)
		}
	}
}

func connectNATS(url string) *nats.Conn {
	for {
		nc, err := nats.Connect(url, nats.Name("opcua-connector"), nats.MaxReconnects(-1))
		if err == nil {
			log.Printf("connected to NATS at %s", url)
			return nc
		}
		log.Printf("waiting for NATS at %s: %v", url, err)
		time.Sleep(3 * time.Second)
	}
}

// openBucket waits for the catalog bucket, which nats-box creates at startup.
func openBucket(js jetstream.JetStream, bucket string) jetstream.KeyValue {
	for {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		kv, err := js.KeyValue(ctx, bucket)
		cancel()
		if err == nil {
			log.Printf("catalog bucket %s ready", bucket)
			return kv
		}
		log.Printf("waiting for KV bucket %s: %v", bucket, err)
		time.Sleep(3 * time.Second)
	}
}

// ---------------------------------------------------------------- session

// heartbeatHandle is the client handle of the server clock subscription,
// used only to check that the session is alive.
const heartbeatHandle = 0

type monitored struct {
	tag    *tagInfo
	itemID uint32 // server-side monitored item id, for Unmonitor
}

type session struct {
	cfg                            *config
	js                             jetstream.JetStream
	catalog                        jetstream.KeyValue
	sampling, publishing, watchdog time.Duration
	rescan                         time.Duration

	c          *opcua.Client
	sub        *opcua.Subscription
	nextHandle uint32
	handles    map[uint32]*monitored
	equipment  map[string]*equipment // by subject
}

func (s *session) run() error {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cfg := s.cfg

	endpoints, err := opcua.GetEndpoints(ctx, cfg.OPCUA.Endpoint)
	if err != nil {
		return fmt.Errorf("get endpoints: %w", err)
	}
	mode := ua.MessageSecurityModeFromString(cfg.OPCUA.SecurityMode)
	ep, err := opcua.SelectEndpoint(endpoints, cfg.OPCUA.SecurityPolicy, mode)
	if err != nil {
		return fmt.Errorf("select endpoint (%s/%s): %w", cfg.OPCUA.SecurityPolicy, cfg.OPCUA.SecurityMode, err)
	}
	// CODESYS advertises its Windows computer name (e.g. DESKTOP-XXXX),
	// which other machines usually can't resolve. Always dial the address
	// we were given instead.
	ep.EndpointURL = cfg.OPCUA.Endpoint

	opts := []opcua.Option{
		opcua.SecurityPolicy(cfg.OPCUA.SecurityPolicy),
		opcua.SecurityMode(mode),
		opcua.SecurityFromEndpoint(ep, ua.UserTokenTypeAnonymous),
		opcua.AuthAnonymous(),
		// Don't let the library reconnect silently in the background: after a
		// PLC restart it can come back without a working subscription. Fail
		// loudly instead and rebuild session + subscription from scratch.
		opcua.AutoReconnect(false),
	}
	if cfg.OPCUA.CertFile != "" && cfg.OPCUA.KeyFile != "" {
		opts = append(opts, opcua.CertificateFile(cfg.OPCUA.CertFile), opcua.PrivateKeyFile(cfg.OPCUA.KeyFile))
	}

	c, err := opcua.NewClient(ep.EndpointURL, opts...)
	if err != nil {
		return err
	}
	if err := c.Connect(ctx); err != nil {
		return fmt.Errorf("connect: %w", err)
	}
	defer c.Close(ctx)
	s.c = c
	log.Printf("connected to OPC UA server at %s (%s/%s)", cfg.OPCUA.Endpoint, cfg.OPCUA.SecurityPolicy, cfg.OPCUA.SecurityMode)

	notifyCh := make(chan *opcua.PublishNotificationData)
	sub, err := c.Subscribe(ctx, &opcua.SubscriptionParameters{Interval: s.publishing}, notifyCh)
	if err != nil {
		return fmt.Errorf("subscribe: %w", err)
	}
	defer sub.Cancel(ctx)
	s.sub = sub
	s.nextHandle = heartbeatHandle + 1
	s.handles = map[uint32]*monitored{}
	s.equipment = map[string]*equipment{}

	// Heartbeat: the server's own clock (Server_ServerStatus_CurrentTime)
	// changes every second, so a healthy subscription always delivers it,
	// even when no plant value is changing.
	watchdog := s.watchdog
	hb := opcua.NewMonitoredItemCreateRequestWithDefaults(
		ua.NewNumericNodeID(0, id.Server_ServerStatus_CurrentTime), ua.AttributeIDValue, heartbeatHandle)
	hb.RequestedParameters.SamplingInterval = 1000
	if res, err := sub.Monitor(ctx, ua.TimestampsToReturnBoth, hb); err != nil || res.Results[0].StatusCode != ua.StatusOK {
		log.Printf("warning: heartbeat not available; watchdog disabled")
		watchdog = 0
	}

	// First discovery right away, then every rescan interval.
	if err := s.discover(ctx); err != nil {
		return err
	}
	rescan := time.NewTicker(s.rescan)
	defer rescan.Stop()

	lastBeat := time.Now()
	check := time.NewTicker(time.Second)
	defer check.Stop()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-check.C:
			if watchdog > 0 && time.Since(lastBeat) > watchdog {
				return fmt.Errorf("no heartbeat from the OPC UA server for %s, rebuilding the session", watchdog)
			}
		case <-rescan.C:
			if err := s.discover(ctx); err != nil {
				return err
			}
		case n, open := <-notifyCh:
			if !open {
				return fmt.Errorf("notification channel closed")
			}
			if n.Error != nil {
				return fmt.Errorf("subscription: %w", n.Error)
			}
			dcn, isData := n.Value.(*ua.DataChangeNotification)
			if !isData {
				continue
			}
			for _, mi := range dcn.MonitoredItems {
				if mi.ClientHandle == heartbeatHandle {
					lastBeat = time.Now()
					continue
				}
				m, known := s.handles[mi.ClientHandle]
				if !known || mi.Value == nil || mi.Value.Value == nil || mi.Value.Value.Value() == nil {
					continue // no value yet
				}
				v, isNum := toFloat(mi.Value.Value.Value())
				if !isNum {
					log.Printf("%s: unsupported type %T", m.tag.Subject, mi.Value.Value.Value())
					continue
				}
				s.publish(m.tag, v, mi.Value)
			}
		}
	}
}

// ---------------------------------------------------------------- discovery

// discover browses for equipment, updates the catalog, and starts or stops
// monitoring so the subscription matches what the server has now.
func (s *session) discover(ctx context.Context) error {
	found := map[string]*equipment{}
	for _, et := range s.cfg.EquipmentTypes {
		list, err := s.findInstances(ctx, et)
		if err != nil {
			return fmt.Errorf("browse for %s: %w", et.Type, err)
		}
		for _, e := range list {
			found[e.Subject] = e
		}
	}

	// Removed equipment: stop monitoring and drop it from the catalog.
	for subj, old := range s.equipment {
		if _, still := found[subj]; still {
			continue
		}
		var ids []uint32
		for h, m := range s.handles {
			for _, t := range old.Tags {
				if m.tag == t {
					ids = append(ids, m.itemID)
					delete(s.handles, h)
				}
			}
		}
		if len(ids) > 0 {
			if _, err := s.sub.Unmonitor(ctx, ids...); err != nil {
				log.Printf("unmonitor %s: %v", subj, err)
			}
		}
		for _, t := range old.Tags {
			s.catalogDelete(t.Subject)
		}
		s.catalogDelete(subj)
		delete(s.equipment, subj)
		log.Printf("removed %s (%s no longer in the server)", subj, old.BrowseName)
	}

	// New or existing equipment: refresh the catalog (only changed entries
	// are written), and monitor what is new.
	subjects := make([]string, 0, len(found))
	for subj := range found {
		subjects = append(subjects, subj)
	}
	sort.Strings(subjects)
	for _, subj := range subjects {
		e := found[subj]
		entry := equipmentEntry{Subject: e.Subject, Equipment: e.Token, BrowseName: e.BrowseName,
			EquipmentType: e.Type.Type, TypeNamespace: e.Type.Namespace, NodeID: e.NodeID}
		for _, t := range e.Tags {
			entry.Tags = append(entry.Tags, t.Tag)
			s.catalogPut(t.Subject, t)
		}
		s.catalogPut(e.Subject, entry)

		if _, known := s.equipment[subj]; known {
			continue
		}
		if err := s.monitor(ctx, e); err != nil {
			return err
		}
		s.equipment[subj] = e
	}
	return nil
}

// findInstances returns every object of the given type, with its members
// and their metadata.
func (s *session) findInstances(ctx context.Context, et equipmentType) ([]*equipment, error) {
	nsa, err := s.c.NamespaceArray(ctx)
	if err != nil {
		return nil, err
	}
	ns := -1
	for i, u := range nsa {
		if u == et.Namespace {
			ns = i
		}
	}
	if ns < 0 {
		log.Printf("namespace %s not in the server (yet): is the information model loaded?", et.Namespace)
		return nil, nil
	}

	typeID, err := s.findType(ctx, uint16(ns), et.Type)
	if err != nil {
		return nil, err
	}
	if typeID == nil {
		log.Printf("type %s not found in namespace %s (index %d)", et.Type, et.Namespace, ns)
		return nil, nil
	}

	root, err := ua.ParseNodeID(s.cfg.OPCUA.BrowseRoot)
	if err != nil {
		return nil, fmt.Errorf("browse_root: %w", err)
	}

	// Breadth-first walk over objects, following hierarchical references.
	// An object whose type definition is our type is an instance; we don't
	// look inside instances for more instances.
	var out []*equipment
	seen := map[string]bool{root.String(): true}
	level := []*ua.NodeID{root}
	for depth := 0; depth < s.cfg.OPCUA.BrowseDepth && len(level) > 0; depth++ {
		var next []*ua.NodeID
		for _, n := range level {
			refs, err := s.c.Node(n).References(ctx, id.HierarchicalReferences, ua.BrowseDirectionForward, ua.NodeClassObject, true)
			if err != nil {
				return nil, err
			}
			for _, r := range refs {
				child := r.NodeID.NodeID
				key := child.String()
				if seen[key] || (child.Namespace() == 0 && child.IntID() == id.Server) {
					continue
				}
				seen[key] = true
				if r.TypeDefinition != nil && r.TypeDefinition.NodeID.String() == typeID.String() {
					e, err := s.readEquipment(ctx, child, r.BrowseName.Name, et)
					if err != nil {
						return nil, err
					}
					out = append(out, e)
					continue
				}
				next = append(next, child)
			}
		}
		level = next
	}
	return out, nil
}

// findType looks for an ObjectType with the given browse name in the given
// namespace, below BaseObjectType.
func (s *session) findType(ctx context.Context, ns uint16, name string) (*ua.NodeID, error) {
	level := []*ua.NodeID{ua.NewNumericNodeID(0, id.BaseObjectType)}
	for depth := 0; depth < 10 && len(level) > 0; depth++ {
		var next []*ua.NodeID
		for _, n := range level {
			refs, err := s.c.Node(n).References(ctx, id.HasSubtype, ua.BrowseDirectionForward, ua.NodeClassObjectType, false)
			if err != nil {
				return nil, err
			}
			for _, r := range refs {
				if r.BrowseName.NamespaceIndex == ns && r.BrowseName.Name == name {
					return r.NodeID.NodeID, nil
				}
				next = append(next, r.NodeID.NodeID)
			}
		}
		level = next
	}
	return nil, nil
}

// readEquipment reads the members (HasComponent variables) of an instance
// and the metadata of each one.
func (s *session) readEquipment(ctx context.Context, node *ua.NodeID, browseName string, et equipmentType) (*equipment, error) {
	tok := token(browseName)
	e := &equipment{
		Token:      tok,
		BrowseName: browseName,
		NodeID:     node.String(),
		Type:       et,
		Subject:    strings.Join(append(locationTokens(s.cfg), tok), "."),
	}
	members, err := s.c.Node(node).References(ctx, id.HasComponent, ua.BrowseDirectionForward, ua.NodeClassVariable, true)
	if err != nil {
		return nil, err
	}
	for _, m := range members {
		t, err := s.readTag(ctx, e, m)
		if err != nil {
			return nil, err
		}
		e.Tags = append(e.Tags, t)
	}
	sort.Slice(e.Tags, func(i, j int) bool { return e.Tags[i].Tag < e.Tags[j].Tag })
	return e, nil
}

func (s *session) readTag(ctx context.Context, e *equipment, m *ua.ReferenceDescription) (*tagInfo, error) {
	n := m.NodeID.NodeID
	t := &tagInfo{
		Subject:       e.Subject + "." + token(m.BrowseName.Name),
		Equipment:     e.Token,
		EquipmentType: e.Type.Type,
		Tag:           token(m.BrowseName.Name),
		BrowseName:    m.BrowseName.Name,
		NodeID:        n.String(),
		node:          n,
	}
	if m.TypeDefinition != nil {
		t.VariableType = variableTypeName(m.TypeDefinition.NodeID)
	}

	// Data type and access level of the member itself.
	attrs, err := s.c.Node(n).Attributes(ctx, ua.AttributeIDDataType, ua.AttributeIDAccessLevel)
	if err != nil {
		return nil, err
	}
	if v := attrs[0].Value; attrs[0].Status == ua.StatusOK && v != nil {
		if dt, ok := v.Value().(*ua.NodeID); ok {
			t.DataType = dataTypeName(dt)
		}
	}
	if v := attrs[1].Value; attrs[1].Status == ua.StatusOK && v != nil {
		if al, ok := v.Value().(uint8); ok {
			t.Writable = ua.AccessLevelType(al)&ua.AccessLevelTypeCurrentWrite != 0
		}
	}

	// Properties: EURange, EngineeringUnits, TrueState, FalseState.
	props, err := s.c.Node(n).References(ctx, id.HasProperty, ua.BrowseDirectionForward, ua.NodeClassVariable, true)
	if err != nil {
		return nil, err
	}
	for _, p := range props {
		v, err := s.c.Node(p.NodeID.NodeID).Value(ctx)
		if err != nil || v == nil {
			continue
		}
		val := v.Value()
		if eo, ok := val.(*ua.ExtensionObject); ok {
			val = eo.Value
		}
		switch p.BrowseName.Name {
		case "EURange":
			switch r := val.(type) {
			case *ua.Range:
				t.Range = &rangeInfo{Low: r.Low, High: r.High}
			case ua.Range:
				t.Range = &rangeInfo{Low: r.Low, High: r.High}
			}
		case "EngineeringUnits":
			var eu *ua.EUInformation
			switch u := val.(type) {
			case *ua.EUInformation:
				eu = u
			case ua.EUInformation:
				eu = &u
			}
			if eu != nil && (eu.UnitID > 0 || text(eu.DisplayName) != "") {
				t.UnitID = eu.UnitID
				t.UnitCode = uneceCode(eu.UnitID)
				t.UnitNamespace = eu.NamespaceURI
				t.Unit = text(eu.DisplayName)
				t.UnitName = text(eu.Description)
				// The UnitId is what identifies the unit; the display name is
				// only a label, and some PLCs (CODESYS) can't easily set it.
				if t.Unit == "" {
					t.Unit = unitSymbol(t.UnitCode)
				}
			}
		case "TrueState":
			t.TrueState = localized(val)
		case "FalseState":
			t.FalseState = localized(val)
		}
	}
	return t, nil
}

// monitor adds monitored items for every tag of a new instance.
func (s *session) monitor(ctx context.Context, e *equipment) error {
	if len(e.Tags) == 0 {
		log.Printf("discovered %s (%s, %s) -> %s, but it has no tags", e.BrowseName, e.NodeID, e.Type.Type, e.Subject)
		return nil
	}
	reqs := make([]*ua.MonitoredItemCreateRequest, 0, len(e.Tags))
	handles := make([]uint32, 0, len(e.Tags))
	for _, t := range e.Tags {
		h := s.nextHandle
		s.nextHandle++
		req := opcua.NewMonitoredItemCreateRequestWithDefaults(t.node, ua.AttributeIDValue, h)
		req.RequestedParameters.SamplingInterval = float64(s.sampling.Milliseconds())
		reqs = append(reqs, req)
		handles = append(handles, h)
	}
	res, err := s.sub.Monitor(ctx, ua.TimestampsToReturnBoth, reqs...)
	if err != nil {
		return fmt.Errorf("monitor %s: %w", e.Subject, err)
	}
	ok := 0
	for i, r := range res.Results {
		if r.StatusCode != ua.StatusOK {
			log.Printf("warning: %s not monitored: %v", e.Tags[i].Subject, r.StatusCode)
			continue
		}
		s.handles[handles[i]] = &monitored{tag: e.Tags[i], itemID: r.MonitoredItemID}
		ok++
	}
	log.Printf("discovered %s (%s) -> %s.* [%d/%d tags]", e.BrowseName, e.Type.Type, e.Subject, ok, len(e.Tags))
	return nil
}

// ---------------------------------------------------------------- NATS

func (s *session) publish(t *tagInfo, v float64, dv *ua.DataValue) {
	ts := dv.SourceTimestamp
	if ts.IsZero() {
		ts = dv.ServerTimestamp
	}
	if ts.IsZero() {
		ts = time.Now()
	}
	quality := "good"
	if dv.Status != ua.StatusOK {
		quality = dv.Status.Error()
	}
	data, err := json.Marshal(reading{
		Value:     v,
		Timestamp: ts.UTC().Format(time.RFC3339Nano),
		Quality:   quality,
	})
	if err != nil {
		log.Printf("marshal: %v", err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	ack, err := s.js.Publish(ctx, t.Subject, data)
	if err != nil {
		log.Printf("publish %s: %v", t.Subject, err)
		return
	}
	if *s.cfg.NATS.LogValues {
		log.Printf("-> %s [%s #%d] %v", t.Subject, ack.Stream, ack.Sequence, v)
	}
}

// catalogPut writes an entry only when it changed, so a rescan that finds
// nothing new leaves the bucket (and anyone watching it) alone.
func (s *session) catalogPut(key string, v any) {
	data, err := json.Marshal(v)
	if err != nil {
		log.Printf("catalog %s: %v", key, err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if cur, err := s.catalog.Get(ctx, key); err == nil && bytes.Equal(cur.Value(), data) {
		return
	} else if err != nil && !errors.Is(err, jetstream.ErrKeyNotFound) {
		log.Printf("catalog get %s: %v", key, err)
	}
	if _, err := s.catalog.Put(ctx, key, data); err != nil {
		log.Printf("catalog put %s: %v", key, err)
		return
	}
	log.Printf("catalog: %s", key)
}

func (s *session) catalogDelete(key string) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := s.catalog.Delete(ctx, key); err != nil {
		log.Printf("catalog delete %s: %v", key, err)
	}
}

// ---------------------------------------------------------------- helpers

// token turns an OPC UA browse name into a subject token:
// "Tank01" -> "tank01", "DischargeValve" -> "discharge_valve".
// Characters NATS gives a meaning to (. * > and spaces) become "_".
func token(s string) string {
	r := []rune(strings.TrimSpace(s))
	var b strings.Builder
	for i, c := range r {
		if unicode.IsUpper(c) && i > 0 {
			prev := r[i-1]
			nextLower := i+1 < len(r) && unicode.IsLower(r[i+1])
			if unicode.IsLower(prev) || unicode.IsDigit(prev) || (unicode.IsUpper(prev) && nextLower) {
				b.WriteByte('_')
			}
		}
		switch {
		case unicode.IsLetter(c) || unicode.IsDigit(c) || c == '-' || c == '_':
			b.WriteRune(unicode.ToLower(c))
		default:
			b.WriteByte('_')
		}
	}
	return b.String()
}

// uneceCode decodes an OPC UA UnitId into its UNECE Rec 20 common code:
// the code's letters packed into an integer, e.g. 4410708 = "CMT", 20529 = "P1".
func uneceCode(unitID int32) string {
	if unitID <= 0 {
		return ""
	}
	var b []byte
	for v := uint32(unitID); v > 0; v >>= 8 {
		c := byte(v & 0xff)
		if !(c >= 'A' && c <= 'Z' || c >= '0' && c <= '9') {
			return ""
		}
		b = append([]byte{c}, b...)
	}
	return string(b)
}

// unitSymbol gives the usual symbol for common UNECE codes, or the code
// itself when it isn't in this short list.
func unitSymbol(code string) string {
	symbols := map[string]string{
		"CMT": "cm", "MMT": "mm", "MTR": "m", "P1": "%",
		"CEL": "°C", "FAH": "°F", "KEL": "K",
		"LTR": "l", "L2": "l/min", "MQH": "m³/h",
		"BAR": "bar", "KPA": "kPa", "PAL": "Pa",
		"KGM": "kg", "TNE": "t",
		"SEC": "s", "MIN": "min", "HUR": "h", "HTZ": "Hz", "RPM": "rpm",
		"WTT": "W", "KWT": "kW", "AMP": "A", "VLT": "V",
	}
	if s, ok := symbols[code]; ok {
		return s
	}
	return code
}

func text(lt *ua.LocalizedText) string {
	if lt == nil {
		return ""
	}
	return lt.Text
}

func localized(v any) string {
	switch t := v.(type) {
	case *ua.LocalizedText:
		return text(t)
	case ua.LocalizedText:
		return t.Text
	case string:
		return t
	}
	return ""
}

func dataTypeName(n *ua.NodeID) string {
	if n.Namespace() == 0 {
		switch n.IntID() {
		case id.Boolean:
			return "Boolean"
		case id.SByte:
			return "SByte"
		case id.Byte:
			return "Byte"
		case id.Int16:
			return "Int16"
		case id.UInt16:
			return "UInt16"
		case id.Int32:
			return "Int32"
		case id.UInt32:
			return "UInt32"
		case id.Int64:
			return "Int64"
		case id.UInt64:
			return "UInt64"
		case id.Float:
			return "Float"
		case id.Double:
			return "Double"
		case id.String:
			return "String"
		}
	}
	return n.String()
}

func variableTypeName(n *ua.NodeID) string {
	if n.Namespace() == 0 {
		switch n.IntID() {
		case id.AnalogItemType:
			return "AnalogItemType"
		case id.TwoStateDiscreteType:
			return "TwoStateDiscreteType"
		case id.DataItemType:
			return "DataItemType"
		case id.BaseDataVariableType:
			return "BaseDataVariableType"
		}
	}
	return n.String()
}

// toFloat turns any numeric or boolean OPC UA value into a float64, so
// booleans arrive as 1/0.
func toFloat(v interface{}) (float64, bool) {
	switch n := v.(type) {
	case bool:
		if n {
			return 1, true
		}
		return 0, true
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int8:
		return float64(n), true
	case int16:
		return float64(n), true
	case int32:
		return float64(n), true
	case int64:
		return float64(n), true
	case uint8:
		return float64(n), true
	case uint16:
		return float64(n), true
	case uint32:
		return float64(n), true
	case uint64:
		return float64(n), true
	default:
		return 0, false
	}
}

func mustDuration(s string, def time.Duration) time.Duration {
	if strings.TrimSpace(s) == "" {
		return def
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		log.Fatalf("bad duration %q: %v", s, err)
	}
	return d
}

func getenv(key, def string) string {
	if v := strings.TrimSpace(os.Getenv(key)); v != "" {
		return v
	}
	return def
}
