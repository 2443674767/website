package voice

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/pion/webrtc/v4"
)

func TestPublicICEListenersUseSameRoutedIPv4(t *testing.T) {
	for _, tc := range []struct {
		name           string
		host, udp, tcp string
		want           string
	}{
		{"route to advertised host", "127.0.0.1", ":0", "0.0.0.0:0", "127.0.0.1"},
		{"explicit UDP address", "192.0.2.1", "127.0.0.1:0", ":0", "127.0.0.1"},
		{"explicit TCP address", "192.0.2.1", ":0", "127.0.0.1:0", "127.0.0.1"},
		{"unmapped local development", "", ":0", ":0", "0.0.0.0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r, err := NewRoom(Config{HostIP: tc.host, UDPAddr: tc.udp, TCPAddr: tc.tcp})
			if err != nil {
				t.Fatal(err)
			}
			defer r.Close()
			type listener interface{ LocalAddr() net.Addr }
			want := net.ParseIP(tc.want)
			udp := r.udp.(listener).LocalAddr().(*net.UDPAddr)
			tcp := r.tcp.(listener).LocalAddr().(*net.TCPAddr)
			if !udp.IP.Equal(want) || !tcp.IP.Equal(want) {
				t.Fatalf("UDP %s and TCP %s must bind %s", udp, tcp, want)
			}
		})
	}
}

// Active TCP must reach the passive candidate on a host that also has loopback.
func TestPublicICECompletesOverTCP(t *testing.T) {
	addrs, err := net.InterfaceAddrs()
	if err != nil {
		t.Fatal(err)
	}
	ip := net.IPv4(127, 0, 0, 1)
	for _, addr := range addrs {
		if network, ok := addr.(*net.IPNet); ok && network.IP.To4() != nil && !network.IP.IsLoopback() && network.IP.IsGlobalUnicast() {
			ip = network.IP
			break
		}
	}
	r, err := NewRoom(Config{HostIP: ip.String(), UDPAddr: ":0", TCPAddr: ":0"})
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()
	engine := webrtc.SettingEngine{}
	engine.SetNetworkTypes([]webrtc.NetworkType{webrtc.NetworkTypeTCP4})
	engine.SetIncludeLoopbackCandidate(true)
	pc, err := webrtc.NewAPI(webrtc.WithSettingEngine(engine)).NewPeerConnection(webrtc.Configuration{})
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	if _, err = pc.AddTransceiverFromKind(webrtc.RTPCodecTypeAudio); err != nil {
		t.Fatal(err)
	}
	connected := make(chan struct{}, 1)
	pc.OnConnectionStateChange(func(state webrtc.PeerConnectionState) {
		if state == webrtc.PeerConnectionStateConnected {
			select {
			case connected <- struct{}{}:
			default:
			}
		}
	})
	offer, err := pc.CreateOffer(nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = pc.SetLocalDescription(offer); err != nil {
		t.Fatal(err)
	}
	answer, err := r.Join(context.Background(), "driver", "Driver", "call", offer)
	if err != nil {
		t.Fatal(err)
	}
	if err = pc.SetRemoteDescription(answer); err != nil {
		t.Fatal(err)
	}
	select {
	case <-connected:
		pair, err := pc.GetTransceivers()[0].Receiver().Transport().ICETransport().GetSelectedCandidatePair()
		if err != nil || pair == nil || pair.Remote.Protocol != webrtc.ICEProtocolTCP {
			t.Fatalf("selected pair: %v, %v", pair, err)
		}
	case <-time.After(8 * time.Second):
		t.Fatalf("ICE TCP did not connect to %s", ip)
	}
}
