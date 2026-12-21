package tests

import (
	"testing"
	"time"

	"github.com/Channel-Commons/channel-protocol/reference/client"
	"github.com/Channel-Commons/channel-protocol/reference/protocol"
	"github.com/Channel-Commons/channel-protocol/reference/service"
)

func TestRegistration(t *testing.T) {
	each(t, "REG-1", func(w *world) {
		reply, err := w.register(w.stranger(), "m-1", "dee")
		w.code("register", err, "")
		same(w, "identity", reply.Identity, &protocol.Identity{ID: "dee"})
	})
	each(t, "REG-2", func(w *world) {
		_, err := w.register(w.stranger(), "m-1", "ben")
		w.code("taken id", err, protocol.Conflict)
		w.code("ben still works", w.ben.Root(w.ctx, "search", protocol.SearchRequest{}, nil), "")
	})
	each(t, "REG-3 REG-4", func(w *world) {
		c := w.stranger()
		first, err := w.register(c, "m-1", "dee")
		w.code("first", err, "")
		again, err := w.register(c, "m-1", "dee")
		w.code("retry", err, "")
		same(w, "reply", again, first)
		_, err = w.register(c, "m-1", "eve")
		w.code("same id, other content", err, protocol.Conflict)
		_, err = w.register(w.stranger(), "m-1", "eve")
		w.code("eve was not registered by the refused message", err, "")
	})
	each(t, "REG-5", func(w *world) {
		c, other := w.stranger(), w.stranger()
		in := protocol.WriteRequest{Channel: "/", ID: "m-1", Content: `{"type":"identity.register","body":{"id":"dee"}}`}
		w.code("write", c.Root(w.ctx, "write_item", in, nil), "")
		var items protocol.ItemList
		w.code("inspect", other.Root(w.ctx, "inspect_queue", protocol.InspectRequest{Channel: "/"}, &items), "")
		same(w, "other sees", len(items.Items), 0)
		var got protocol.PullResult
		w.code("pull", other.Root(w.ctx, "pull_item", protocol.PullRequest{Channel: "/"}, &got), "")
		same(w, "other pulls", content(got), "(none)")
		w.code("inspect", c.Root(w.ctx, "inspect_queue", protocol.InspectRequest{Channel: "/"}, &items), "")
		same(w, "applicant sees", len(items.Items), 1)
		w.code("pull", c.Root(w.ctx, "pull_item", protocol.PullRequest{Channel: "/"}, &got), "")
		w.code("other acknowledges", other.Root(w.ctx, "ack_item", protocol.AckRequest{Channel: "/", Lease: got.Lease}, nil), protocol.Conflict)
	})
	each(t, "REG-6", func(w *world) {
		_, err := w.register(w.stranger(), "m-1", "Not Valid")
		w.code("bad id", err, protocol.InvalidRequest)
	})
}

func TestServices(t *testing.T) {
	each(t, "SVC-1", func(w *world) {
		w.serve(text())
		var found protocol.ServiceList
		w.code("search", w.ben.Root(w.ctx, "search", protocol.SearchRequest{Q: "questions"}, &found), "")
		same(w, "count", len(found.Services), 1)
		s := found.Services[0]
		same(w, "service", []string{s.Address, s.Owner, s.Status}, []string{"helpdesk.example.net", "ana", "online"})
		same(w, "channel", s.Channels[1].Address, "helpdesk.example.net/answers")
	})
	each(t, "SVC-2", func(w *world) {
		w.serve(text())
		cfg := text()
		cfg.Owner = "ben"
		_, err := w.ben.Send(w.ctx, "m-2", w.offer(w.start(cfg)))
		w.code("same name", err, protocol.Conflict)
	})
	each(t, "SVC-3 SVC-4 SVC-10", func(w *world) {
		r := w.start(text())
		offer := w.offer(r)
		_, err := w.stranger().Send(w.ctx, "m-1", offer)
		w.code("no identity", err, protocol.AccessDenied)
		_, err = w.ben.Send(w.ctx, "m-1", offer)
		w.code("not the named owner", err, protocol.AccessDenied)
		err = w.ben.Via.Call(w.ctx, r.url, "", "request_access", protocol.AccessRequest{Channel: "/answers", Right: "read"}, nil, nil)
		w.code("unregistered service", err, protocol.Unavailable)
	})
	each(t, "SVC-5", func(w *world) {
		offer := w.offer(w.start(text()))
		offer.Body.Channels[0].Stream = "smell"
		_, err := w.ana.Send(w.ctx, "m-1", offer)
		w.code("stream type", err, protocol.InvalidRequest)
		offer.Body.Channels[0].Stream, offer.Body.Channels[0].QueueMode = "text", ""
		_, err = w.ana.Send(w.ctx, "m-2", offer)
		w.code("queue without a mode", err, protocol.InvalidRequest)
	})
	each(t, "SVC-11", func(w *world) {
		values := []string{"resume", "skip_ahead", "restart"}
		cfg := text()
		cfg.Channels = nil
		for _, v := range values {
			cfg.Channels = append(cfg.Channels, service.ChannelConfig{Channel: protocol.Channel{Name: v, Description: "News", Path: "/" + v[:4], Delivery: "broadcast", Stream: "text", OnWake: v}})
		}
		r, _ := w.serve(cfg)
		var found protocol.ServiceList
		w.code("search", w.ben.Root(w.ctx, "search", protocol.SearchRequest{Q: "helpdesk"}, &found), "")
		for i, v := range values {
			same(w, "on_wake", found.Services[0].Channels[i].OnWake, v)
		}
		d, err := w.ben.Describe(w.ctx, r.url)
		w.code("describe", err, "")
		same(w, "nothing left to register", d.Offered == nil, true)
		change := func(c protocol.Channel) error {
			_, err := w.ana.Send(w.ctx, client.NewID(), protocol.Message{Type: "service.update", Body: protocol.MessageBody{Name: "helpdesk", Channels: []protocol.Channel{c}}})
			return err
		}
		c := cfg.Channels[0].Channel
		c.OnWake = "later"
		w.code("unknown value", change(c), protocol.InvalidRequest)
		c.OnWake, c.Delivery, c.QueueMode = "resume", "queue", "remove"
		w.code("a queue", change(c), protocol.InvalidRequest)
	})
	each(t, "SVC-URL", func(w *world) {
		w.assign = true
		w.startRoot()
		_, err := w.ana.Send(w.ctx, "m-1", w.offer(w.start(text())))
		w.code("owner chooses a URL", err, protocol.InvalidRequest)
	})
	each(t, "SVC-6 SVC-9", func(w *world) {
		r, _ := w.serve(text())
		update := protocol.Message{Type: "service.update", Body: protocol.MessageBody{Name: "helpdesk", Description: "New"}}
		_, err := w.ben.Send(w.ctx, "m-1", update)
		w.code("update by another", err, protocol.AccessDenied)
		_, err = w.ana.Send(w.ctx, "m-1", update)
		w.code("update by owner", err, "")
		s, err := w.ben.Find(w.ctx, "helpdesk")
		w.code("lookup", err, "")
		same(w, "description", s.Description, "New")

		_, err = w.ana.Send(w.ctx, "m-2", protocol.Message{Type: "service.withdraw", Body: protocol.MessageBody{Name: "helpdesk"}})
		w.code("withdraw", err, "")
		_, err = w.ben.Find(w.ctx, "helpdesk")
		w.code("lookup", err, protocol.NotFound)
		w.until("the service closes", func() bool { d, err := w.ben.Describe(w.ctx, r.url); return err == nil && !d.Registered })
		cfg := text()
		cfg.Owner = "ben"
		_, err = w.ben.Send(w.ctx, "m-3", w.offer(w.start(cfg)))
		w.code("name stays reserved", err, protocol.Conflict)
	})
	each(t, "SVC-7", func(w *world) {
		w.stale = 500 * time.Millisecond
		w.startRoot()
		r, _ := w.serve(text())
		r.stop()
		w.until("it is stale", func() bool { s, err := w.ben.Find(w.ctx, "helpdesk"); return err == nil && s.Status == "stale" })
	})
	each(t, "SVC-8", func(w *world) {
		w.serve(text())
		c := w.stranger()
		in := protocol.WriteRequest{Channel: "/", ID: "m-1", Content: `{"type":"identity.register","body":{"id":"dee"}}`}
		w.code("write", c.Root(w.ctx, "write_item", in, nil), "")
		w.startRoot()
		var got protocol.PullResult
		w.code("pull", c.Root(w.ctx, "pull_item", protocol.PullRequest{Channel: "/"}, &got), "")
		same(w, "reply kept", got.Item != nil, true)
		s, err := c.Find(w.ctx, "helpdesk")
		w.code("lookup with the new identity", err, "")
		same(w, "owner", s.Owner, "ana")
	})
}

func TestIdentity(t *testing.T) {
	each(t, "IDN-1", func(w *world) {
		w.life = 2 * time.Second
		w.startRoot()
		_, s := w.serve(text())
		cfg := text()
		cfg.Name = "other"
		_, other := w.serve(cfg)
		call := func(bearer string) error {
			return w.ben.Via.Call(w.ctx, s.URL, bearer, "list_access", protocol.AccessList{}, nil, nil)
		}
		good, err := w.ben.Token(w.ctx, s.Address)
		w.code("token", err, "")
		w.code("good token", call(good), "")
		w.code("no credential", call(""), protocol.Unauthenticated)
		elsewhere, err := w.ben.Token(w.ctx, other.Address)
		w.code("token", err, "")
		w.code("token for another service", call(elsewhere), protocol.Unauthenticated)
		w.code("proof", call(w.ben.Key.Proof(testNetwork)), protocol.Unauthenticated)
		now := time.Now()
		w.code("token from another network", call(protocol.NewKey().Sign(protocol.TokenKind, protocol.Claims{Issuer: testNetwork,
			Subject: "ana", Audience: s.Address, IssuedAt: now.Unix(), ExpiresAt: now.Add(time.Minute).Unix()})), protocol.Unauthenticated)
		time.Sleep(3 * time.Second)
		w.code("expired token", call(good), protocol.Unauthenticated)
	})
	each(t, "REV-1 INP-1", func(w *world) {
		_, s := w.serve(text())
		old := client.WithRevision(w.ctx, "draft-2001-01-01")
		err := w.ben.Do(old, s, "list_access", protocol.AccessList{}, nil)
		w.code("revision", err, protocol.UnsupportedRevision)
		same(w, "supported", protocol.AsError(err).Supported, protocol.Revisions)
		err = w.ben.Do(w.ctx, s, "request_access", map[string]string{"channel": "/answers", "rihgt": "read"}, nil)
		w.code("unknown field", err, protocol.InvalidRequest)
	})
}

func TestAccess(t *testing.T) {
	each(t, "ACC-1 ACC-2 ACC-3 ACC-4 ACC-7", func(w *world) {
		_, s := w.serve(text())
		_, err := w.pull(w.ben, s, "/questions", 0)
		w.code("pull without a grant", err, protocol.AccessDenied)
		same(w, "closed right", w.access(w.ben, s, "/questions", "read"), "refused")
		same(w, "open right", w.access(w.ben, s, "/questions", "write"), "granted")
		w.code("write", w.write(w.ben, s, "/questions", "q-1", "Hello?"), "")
		_, err = w.pull(w.ben, s, "/questions", 0)
		w.code("write-only pull", err, protocol.AccessDenied)

		say := protocol.PublishRequest{Channel: "/answers", ID: "a-1", Content: "hi"}
		same(w, "ask", w.access(w.ben, s, "/answers", "write"), "pending")
		w.code("publish while pending", w.ben.Do(w.ctx, s, "publish", say, nil), protocol.AccessDenied)
		grant := protocol.AccessDecision{Identity: "ben", Channel: "/answers", Right: "write", Decision: "grant"}
		w.code("ben decides", w.ben.Do(w.ctx, s, "decide_access", grant, nil), protocol.AccessDenied)
		w.decide(s, grant)
		w.code("publish once granted", w.ben.Do(w.ctx, s, "publish", say, nil), "")
	})
	for name, end := range map[string]protocol.AccessDecision{
		"ACC-5": {Decision: "withdraw"}, "ACC-6": {Decision: "grant", ExpiresIn: 1}} {
		each(t, name, func(w *world) {
			_, s := w.serve(text())
			same(w, "access", w.access(w.ben, s, "/answers", "read"), "granted")
			done := make(chan time.Time, 1)
			go func() {
				_, _ = w.ben.Listen(w.ctx, s, protocol.ListenRequest{Channel: "/answers", MaxItems: 10, TimeoutSeconds: 30}, nil)
				done <- time.Now()
			}()
			time.Sleep(300 * time.Millisecond)
			w.decide(s, protocol.AccessDecision{Identity: "ben", Channel: "/answers", Right: "read",
				Decision: end.Decision, ExpiresIn: end.ExpiresIn})
			start := time.Now()
			if took := (<-done).Sub(start); took > 5*time.Second {
				w.t.Fatalf("the stream ended after %v", took)
			}
			if again := w.access(w.ben, s, "/answers", "read"); again == "granted" {
				w.t.Fatal("asking again restored access")
			}
			_, err := w.ben.Listen(w.ctx, s, protocol.ListenRequest{Channel: "/answers"}, nil)
			w.code("listen again", err, protocol.AccessDenied)
		})
	}
	each(t, "ACC-8 ACC-9", func(w *world) {
		r, s := w.serve(text())
		in := protocol.ForwardedAccessRequest{Service: "helpdesk", Channel: "/answers", Right: "read"}
		var out protocol.GrantResult
		w.code("through the root", w.ben.Root(w.ctx, "request_access", in, &out), "")
		same(w, "forwarded", out.Grant.Status, w.access(w.ben, s, "/answers", "read"))
		var c protocol.Connection
		w.code("connect through the root", w.ben.Root(w.ctx, "connect", protocol.ForwardedConnectRequest{Service: "helpdesk", Channel: "/answers"}, &c), "")
		same(w, "direct url", c.URL, r.url+"/answers")
		w.code("refusal through the root", w.cal.Root(w.ctx, "connect", protocol.ForwardedConnectRequest{Service: "helpdesk", Channel: "/answers"}, nil), protocol.AccessDenied)
		r.stop()
		w.code("service stopped", w.ben.Root(w.ctx, "request_access", in, nil), protocol.Unavailable)
	})
}
