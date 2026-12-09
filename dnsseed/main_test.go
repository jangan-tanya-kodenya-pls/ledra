package main

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/miekg/dns"
)

// End-to-end: node palsu di TCP -> crawler -> DNS query lewat UDP.
func TestSeedEndToEnd(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			c.Close()
		}
	}()
	_, port, _ := net.SplitHostPort(ln.Addr().String())

	pm := NewPeerManager([]string{"127.0.0.1", "127.0.0.2"}) // .2 tidak punya listener
	(&Crawler{pm: pm, p2pPort: port, timeout: time.Second}).scan(context.Background())

	pc, _ := net.ListenPacket("udp", "127.0.0.1:0")
	srv := &dns.Server{PacketConn: pc, Handler: dnsHandler(pm, "seed.lokal.test.")}
	go srv.ActivateAndServe()
	defer srv.Shutdown()
	time.Sleep(100 * time.Millisecond)

	ask := func(name string, qt uint16) *dns.Msg {
		q := new(dns.Msg).SetQuestion(name, qt)
		r, _, err := new(dns.Client).Exchange(q, pc.LocalAddr().String())
		if err != nil {
			t.Fatal(err)
		}
		return r
	}
	if r := ask("seed.lokal.test.", dns.TypeA); len(r.Answer) != 1 || r.Answer[0].(*dns.A).A.String() != "127.0.0.1" || r.Answer[0].Header().Ttl != 60 {
		t.Fatalf("jawaban A salah: %v", r.Answer)
	}
	if r := ask("lain.test.", dns.TypeA); r.Rcode != dns.RcodeRefused {
		t.Fatalf("domain asing harus REFUSED, dapat %d", r.Rcode)
	}
}
