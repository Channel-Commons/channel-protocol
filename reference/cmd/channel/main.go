// Command channel is a client for people: it registers an identity, finds
// services, asks for access and uses channels.
package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/client"
	"github.com/Channel-Commons/channel-protocol/reference/protocol"
	"github.com/Channel-Commons/channel-protocol/reference/store"
)

const usage = `Usage: channel [-home DIR] [-mcp] COMMAND

Identity
  register -network URL -id ID [-name NAME]   register on a network
  join -network URL                           use a network that recognises this device, without a key
  app list                                    show the apps that you allow to act for you
  app remove ID                               stop an app from acting for you
  whoami                                      show the stored identity

Services
  find [WORDS]                                search services and channels
  describe SERVICE                            show a service and its operations
  service register URL|NAME                   become the owner of a service that names you
  service update URL|NAME                     register changed channels or description
  service withdraw NAME                       remove a service from the network

  call [-through] SERVICE OPERATION [NAME=VALUE ...]
                                              use an operation that the service adds, directly
                                              or through the network

Access
  access request SERVICE/CHANNEL read|write
  access list SERVICE
  access grant|refuse|withdraw SERVICE/CHANNEL read|write IDENTITY [SECONDS]

Channels
  watch [-parts video|audio] [-o FILE] [-for DURATION] SERVICE/CHANNEL
  listen [-n ITEMS] SERVICE/CHANNEL           follow a text broadcast
  publish SERVICE/CHANNEL TEXT                send to a text broadcast
  inspect SERVICE/CHANNEL                     list a queue without reading it
  write SERVICE/CHANNEL TEXT                  add to a queue
  pull [-keep] SERVICE/CHANNEL                read the next item and consume it
`

// profile is what the client remembers between runs. After join, it has no key.
type profile struct {
	Network  string            `json:"network"`
	Identity protocol.Identity `json:"identity"`
	Key      protocol.Key      `json:"key,omitzero"`
	// Pending is a registration that may not have finished.
	Pending *pending `json:"pending,omitempty"`
}

type pending struct {
	Message  string            `json:"message"`
	Identity protocol.Identity `json:"identity"`
}

type app struct {
	path string
	p    profile
	c    *client.Client
	mcp  bool
}

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := run(ctx); err != nil && !errors.Is(err, context.Canceled) {
		fmt.Fprintln(os.Stderr, "channel:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context) error {
	config, _ := os.UserHomeDir()
	home := flag.String("home", filepath.Join(config, ".config", "channel"), "where the key and identity are kept")
	useMCP := flag.Bool("mcp", false, "use MCP instead of REST")
	flag.Usage = func() { fmt.Fprint(os.Stderr, usage) }
	flag.Parse()
	args := flag.Args()
	if len(args) == 0 {
		flag.Usage()
		return errors.New("no command given")
	}
	a := &app{path: filepath.Join(*home, "identity.json"), mcp: *useMCP}
	if err := store.Load(a.path, &a.p); err != nil {
		return err
	}
	switch args[0] {
	case "register":
		return a.register(ctx, args[1:])
	case "join":
		return a.join(ctx, args[1:])
	}
	if a.p.Identity.ID == "" {
		return errors.New("register an identity first")
	}
	a.connect()
	commands := map[string]func(context.Context, []string) error{
		"whoami": a.whoami, "find": a.find, "describe": a.describe, "service": a.service, "access": a.access, "call": a.call, "app": a.app,
		"watch": a.watch, "listen": a.listen, "publish": a.publish, "inspect": a.inspect, "write": a.write, "pull": a.pull,
	}
	command, ok := commands[args[0]]
	if !ok {
		flag.Usage()
		return fmt.Errorf("unknown command %s", args[0])
	}
	return command(ctx, args[1:])
}

func (a *app) connect() { a.c = client.New(a.p.Network, a.p.Key, &http.Client{}, a.mcp) }

func show(v any) error {
	raw, err := json.MarshalIndent(v, "", "  ")
	fmt.Println(string(raw))
	return err
}

// need parses flags and requires a number of arguments.
func need(f *flag.FlagSet, args []string, n int) ([]string, error) {
	if err := f.Parse(args); err != nil {
		return nil, err
	}
	if f.NArg() < n {
		return nil, fmt.Errorf("%s needs %d argument(s). Run channel without arguments for help", f.Name(), n)
	}
	return f.Args(), nil
}

func flags(name string) *flag.FlagSet { return flag.NewFlagSet(name, flag.ContinueOnError) }

func (a *app) register(ctx context.Context, args []string) error {
	f := flags("register")
	network := f.String("network", "", "entry URL of the network")
	id := f.String("id", "", "identifier, unique in the network")
	name := f.String("name", "", "display name")
	if _, err := need(f, args, 0); err != nil {
		return err
	}
	if *network == "" || *id == "" {
		return errors.New("register needs -network and -id")
	}
	want := protocol.Identity{ID: *id, DisplayName: *name}
	if a.p.Identity.ID != "" {
		return fmt.Errorf("already registered as %s on %s", a.p.Identity.ID, a.p.Network)
	}
	if a.p.Key.IsZero() {
		a.p.Key = protocol.NewKey()
	}
	if a.p.Pending != nil && a.p.Network != *network {
		return fmt.Errorf("an earlier registration on %s may have succeeded. Finish it first, or use another -home", a.p.Network)
	}
	a.p.Network = *network
	a.connect()
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	// Finish an interrupted registration before trying anything else.
	if a.p.Pending != nil {
		if err := a.finish(ctx); err == nil || a.p.Pending != nil {
			return err
		}
	}
	a.p.Pending = &pending{Message: client.NewID(), Identity: want}
	if err := store.Save(a.path, a.p); err != nil {
		return err
	}
	return a.finish(ctx)
}

// finish sends the pending registration. Pending is cleared once the network
// has answered, whatever the answer.
func (a *app) finish(ctx context.Context) error {
	want := a.p.Pending.Identity
	reply, err := a.c.Send(ctx, a.p.Pending.Message, protocol.Message{Type: "identity.register",
		Body: protocol.MessageBody{ID: want.ID, DisplayName: want.DisplayName}})
	if err != nil && reply == nil {
		return err
	}
	a.p.Pending = nil
	if reply.OK {
		a.p.Identity = *reply.Identity
	}
	if saveErr := store.Save(a.path, a.p); saveErr != nil {
		return saveErr
	}
	if err == nil {
		fmt.Printf("Registered %s on %s\n", a.p.Identity.ID, a.p.Network)
	}
	return err
}

func (a *app) whoami(ctx context.Context, _ []string) error {
	d, err := a.c.Network(ctx)
	if err != nil {
		return err
	}
	return show(map[string]any{"identity": a.p.Identity, "network": d.Network.Name, "entry": a.p.Network, "key": a.key()})
}

func (a *app) key() string {
	if a.p.Key.IsZero() {
		return "none, the network recognises this device"
	}
	return a.p.Key.Public()
}

func (a *app) join(ctx context.Context, args []string) error {
	f := flags("join")
	network := f.String("network", "", "entry URL of the network")
	if _, err := need(f, args, 0); err != nil {
		return err
	}
	if *network == "" {
		return errors.New("join needs -network")
	}
	if a.p.Identity.ID != "" || !a.p.Key.IsZero() {
		return fmt.Errorf("already registered on %s. Use another -home", a.p.Network)
	}
	a.p.Network = *network
	a.connect()
	d, err := a.c.Network(ctx)
	if err != nil {
		return err
	}
	if !slices.Contains(d.Network.Identification, protocol.ByConnection) {
		return errors.New("this network does not recognise devices. Use register")
	}
	var out protocol.TokenResult
	if err := a.c.Root(ctx, "issue_token", protocol.TokenRequest{Audience: d.Service.Address}, &out); err != nil {
		return err
	}
	a.p.Identity.ID = out.Identity
	if err := store.Save(a.path, a.p); err != nil {
		return err
	}
	fmt.Printf("%s recognises this device as %s\n", d.Network.Name, out.Identity)
	return nil
}

func (a *app) app(ctx context.Context, args []string) error {
	args, err := need(flags("app"), args, 1)
	if err != nil {
		return err
	}
	var out protocol.AppList
	switch {
	case args[0] == "list":
		err = a.c.Root(ctx, "list_apps", nil, &out)
	case args[0] == "remove" && len(args) == 2:
		err = a.c.Root(ctx, "remove_app", protocol.AppRequest{App: args[1]}, &out)
	default:
		return errors.New("wrong arguments. Run channel without arguments for help")
	}
	if err != nil {
		return err
	}
	return show(out.Apps)
}

func (a *app) find(ctx context.Context, args []string) error {
	var out protocol.ServiceList
	if err := a.c.Root(ctx, "search", protocol.SearchRequest{Q: strings.Join(args, " ")}, &out); err != nil {
		return err
	}
	for _, s := range out.Services {
		fmt.Printf("%s  %s  owner %s\n  %s\n", s.Address, s.Status, s.Owner, s.Description)
		for _, c := range s.Channels {
			kind := c.Delivery + " " + c.Stream
			if c.OnWake != "" {
				kind += ", on wake " + c.OnWake
			}
			fmt.Printf("  %s  %s  %s\n", c.Address, kind, c.Description)
		}
	}
	if len(out.Services) == 0 {
		fmt.Println("Nothing found")
	}
	return nil
}

func (a *app) describe(ctx context.Context, args []string) error {
	args, err := need(flags("describe"), args, 1)
	if err != nil {
		return err
	}
	s, err := a.c.Find(ctx, args[0])
	if err != nil {
		return err
	}
	d, err := a.c.Describe(ctx, s.URL)
	if err != nil {
		return err
	}
	return show(d)
}

// base turns a service name into the URL its network would assign.
func (a *app) base(ctx context.Context, target string) (string, error) {
	if strings.Contains(target, "://") {
		return target, nil
	}
	d, err := a.c.Network(ctx)
	if err != nil {
		return "", err
	}
	return "https://" + target + "." + d.Network.Name, nil
}

func (a *app) service(ctx context.Context, args []string) error {
	args, err := need(flags("service"), args, 2)
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	m := protocol.Message{Type: "service." + args[0]}
	switch args[0] {
	case "withdraw":
		m.Body.Name = args[1]
	case "register", "update":
		base, err := a.base(ctx, args[1])
		if err != nil {
			return err
		}
		d, err := a.c.Describe(ctx, base)
		if err != nil {
			return err
		}
		m.Body.Description, m.Body.Channels = d.Service.Description, d.Service.Channels
		if d.Offered != nil {
			m.Body.Description, m.Body.Channels = d.Offered.Description, d.Offered.Channels
		}
		if args[0] == "update" {
			m.Body.Name = d.Service.Name
			break
		}
		if d.Consent == "" {
			return errors.New("the service is already registered, or has not reached its network yet")
		}
		m.Body.Consent = d.Consent
		if strings.HasPrefix(base, "http://") {
			m.Body.URL = strings.TrimSuffix(base, "/")
		}
	default:
		return fmt.Errorf("unknown service command %s", args[0])
	}
	reply, err := a.c.Send(ctx, client.NewID(), m)
	if err != nil {
		return err
	}
	return show(reply.Service)
}

// at resolves SERVICE/CHANNEL through the network.
func (a *app) at(ctx context.Context, target string) (*protocol.Service, string, error) {
	name, path, ok := strings.Cut(target, "/")
	if !ok || path == "" {
		return nil, "", fmt.Errorf("%s should look like service/channel", target)
	}
	s, err := a.c.Find(ctx, name)
	return s, "/" + path, err
}

func (a *app) access(ctx context.Context, args []string) error {
	args, err := need(flags("access"), args, 2)
	if err != nil {
		return err
	}
	if args[0] == "list" {
		s, err := a.c.Find(ctx, args[1])
		if err != nil {
			return err
		}
		var out protocol.GrantList
		if err := a.c.Do(ctx, s, "list_access", protocol.AccessList{}, &out); err != nil {
			return err
		}
		return show(out.Grants)
	}
	s, path, err := a.at(ctx, args[1])
	if err != nil {
		return err
	}
	var out protocol.GrantResult
	switch {
	case args[0] == "request" && len(args) == 3:
		err = a.c.Do(ctx, s, "request_access", protocol.AccessRequest{Channel: path, Right: args[2]}, &out)
	case len(args) == 4 || len(args) == 5:
		in := protocol.AccessDecision{Decision: args[0], Channel: path, Right: args[2], Identity: args[3]}
		if len(args) == 5 {
			if _, err := fmt.Sscan(args[4], &in.ExpiresIn); err != nil {
				return fmt.Errorf("%s is not a number of seconds", args[4])
			}
		}
		err = a.c.Do(ctx, s, "decide_access", in, &out)
	default:
		return errors.New("wrong arguments. Run channel without arguments for help")
	}
	if err != nil {
		return err
	}
	return show(out.Grant)
}

// ask requests a right and explains any answer other than granted.
func (a *app) ask(ctx context.Context, s *protocol.Service, path, right string) error {
	var out protocol.GrantResult
	if err := a.c.Do(ctx, s, "request_access", protocol.AccessRequest{Channel: path, Right: right}, &out); err != nil {
		return err
	}
	switch out.Grant.Status {
	case "granted":
		return nil
	case "pending":
		return fmt.Errorf("access to %s%s is waiting for %s to approve it", s.Name, path, s.Owner)
	}
	return fmt.Errorf("access to %s%s: %s", s.Name, path, out.Grant.Status)
}

func (a *app) listen(ctx context.Context, args []string) error {
	f := flags("listen")
	n := f.Int("n", 0, "stop after this many items")
	args, err := need(f, args, 1)
	if err != nil {
		return err
	}
	s, path, err := a.at(ctx, args[0])
	if err != nil {
		return err
	}
	if err := a.ask(ctx, s, path, protocol.Read); err != nil {
		return err
	}
	for got := 0; *n == 0 || got < *n; {
		most := 1000
		if *n > 0 {
			most = *n - got
		}
		items, err := a.c.Listen(ctx, s, protocol.ListenRequest{Channel: path, MaxItems: most, TimeoutSeconds: 300},
			func(item protocol.Item) { fmt.Printf("%d  %s: %s\n", item.Sequence, item.Writer, item.Content) })
		if err != nil {
			return err
		}
		got += len(items)
	}
	return nil
}

func (a *app) publish(ctx context.Context, args []string) error {
	args, err := need(flags("publish"), args, 2)
	if err != nil {
		return err
	}
	s, path, err := a.at(ctx, args[0])
	if err != nil {
		return err
	}
	if err := a.ask(ctx, s, path, protocol.Write); err != nil {
		return err
	}
	var out protocol.ItemResult
	if err := a.c.Do(ctx, s, "publish", protocol.PublishRequest{Channel: path, ID: client.NewID(), Content: strings.Join(args[1:], " ")}, &out); err != nil {
		return err
	}
	return show(out.Item)
}

func (a *app) write(ctx context.Context, args []string) error {
	args, err := need(flags("write"), args, 2)
	if err != nil {
		return err
	}
	s, path, err := a.at(ctx, args[0])
	if err != nil {
		return err
	}
	if err := a.ask(ctx, s, path, protocol.Write); err != nil {
		return err
	}
	var out protocol.ItemResult
	if err := a.c.Do(ctx, s, "write_item", protocol.WriteRequest{Channel: path, ID: client.NewID(), Content: strings.Join(args[1:], " ")}, &out); err != nil {
		return err
	}
	return show(out.Item)
}

func (a *app) inspect(ctx context.Context, args []string) error {
	args, err := need(flags("inspect"), args, 1)
	if err != nil {
		return err
	}
	s, path, err := a.at(ctx, args[0])
	if err != nil {
		return err
	}
	var out protocol.ItemList
	if err := a.c.Do(ctx, s, "inspect_queue", protocol.InspectRequest{Channel: path}, &out); err != nil {
		return err
	}
	return show(out.Items)
}

func (a *app) pull(ctx context.Context, args []string) error {
	f := flags("pull")
	keep := f.Bool("keep", false, "do not consume the item")
	args, err := need(f, args, 1)
	if err != nil {
		return err
	}
	s, path, err := a.at(ctx, args[0])
	if err != nil {
		return err
	}
	var out protocol.PullResult
	if err := a.c.Do(ctx, s, "pull_item", protocol.PullRequest{Channel: path}, &out); err != nil {
		return err
	}
	if out.Item == nil {
		fmt.Println("The queue has nothing for you")
		return nil
	}
	if err := show(out); err != nil || *keep {
		return err
	}
	return a.c.Do(ctx, s, "ack_item", protocol.AckRequest{Channel: path, Lease: out.Lease}, nil)
}

// call uses one of a service's own operations. Its schema says which values
// are text.
func (a *app) call(ctx context.Context, args []string) error {
	f := flags("call")
	through := f.Bool("through", false, "ask the network to pass the request on")
	args, err := need(f, args, 2)
	if err != nil {
		return err
	}
	s, err := a.c.Find(ctx, args[0])
	if err != nil {
		return err
	}
	d, err := a.c.Describe(ctx, s.URL)
	if err != nil {
		return err
	}
	i := slices.IndexFunc(d.Operations, func(op protocol.Operation) bool { return op.Name == args[1] && op.Right != "" })
	if i < 0 {
		return fmt.Errorf("%s does not add an operation %s", s.Name, args[1])
	}
	op := d.Operations[i]
	var schema struct {
		Properties map[string]struct {
			Type any `json:"type"`
		} `json:"properties"`
	}
	if err := json.Unmarshal(op.Input, &schema); err != nil {
		return err
	}
	in := map[string]any{}
	for _, arg := range args[2:] {
		name, value, ok := strings.Cut(arg, "=")
		if !ok {
			return fmt.Errorf("%s should look like name=value", arg)
		}
		in[name] = value
		if schema.Properties[name].Type != "string" && json.Valid([]byte(value)) {
			in[name] = json.RawMessage(value)
		}
	}
	if err := a.ask(ctx, s, op.Channel, op.Right); err != nil {
		return err
	}
	var out json.RawMessage
	if *through {
		err = a.c.Root(ctx, "call_service", protocol.CallRequest{Service: s.Name, Operation: op.Name, Input: in}, &out)
	} else {
		err = a.c.Do(ctx, s, op.Name, in, &out)
	}
	if err != nil {
		return err
	}
	return show(out)
}
