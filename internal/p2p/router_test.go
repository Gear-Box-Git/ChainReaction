package p2p

import (
	"context"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

const service = "urn:schemas-upnp-org:service:WANIPConnection:1"

// fakeRouter answers UPnP searches on the network of ip.
func fakeRouter(t *testing.T, ip netip.Addr, mapped *atomic.Value) {
	listener, err := net.Listen("tcp", netip.AddrPortFrom(ip, 0).String())
	if err != nil {
		t.Skip(err)
	}
	server := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/device.xml" {
			fmt.Fprintf(w, `<?xml version="1.0"?><root xmlns="urn:schemas-upnp-org:device-1-0"><device>
				<deviceType>urn:schemas-upnp-org:device:InternetGatewayDevice:1</deviceType>
				<serviceList><service><serviceType>%s</serviceType><controlURL>/control</controlURL></service></serviceList>
				</device></root>`, service)
			return
		}
		body, _ := io.ReadAll(r.Body)
		action := strings.Trim(r.Header.Get("SOAPAction"), `"`)
		action = action[strings.Index(action, "#")+1:]
		if action == "AddPortMapping" {
			mapped.Store(string(body))
		}
		fmt.Fprintf(w, `<?xml version="1.0"?><s:Envelope xmlns:s="http://schemas.xmlsoap.org/soap/envelope/"><s:Body>
			<u:%[1]sResponse xmlns:u="%[2]s"><NewExternalIPAddress>8.8.4.4</NewExternalIPAddress></u:%[1]sResponse>
			</s:Body></s:Envelope>`, action, service)
	}))
	server.Listener.Close()
	server.Listener = listener
	server.Start()
	t.Cleanup(server.Close)

	socket, err := net.ListenMulticastUDP("udp4", nil, &net.UDPAddr{IP: net.IPv4(239, 255, 255, 250), Port: 1900})
	if err != nil {
		t.Skip(err)
	}
	t.Cleanup(func() { socket.Close() })
	go func() {
		buf := make([]byte, 1500)
		for {
			n, from, err := socket.ReadFrom(buf)
			if err != nil {
				return
			}
			if strings.Contains(string(buf[:n]), service) {
				fmt.Fprintf(writerTo{socket, from}, "HTTP/1.1 200 OK\r\nST: %s\r\nUSN: x::%s\r\nLOCATION: %s/device.xml\r\n\r\n", service, service, server.URL)
			}
		}
	}()
}

type writerTo struct {
	net.PacketConn
	to net.Addr
}

func (w writerTo) Write(b []byte) (int, error) { return w.WriteTo(b, w.to) }

// This is how a port is opened on Android, where the usual search fails.
func TestOpenPortFromKnownAddress(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("its firewall drops the search")
	}
	probe, err := net.Dial("udp", "192.0.2.1:9") // sends nothing, but picks our address
	if err != nil {
		t.Skip(err)
	}
	ip := probe.LocalAddr().(*net.UDPAddr).AddrPort().Addr().Unmap()
	probe.Close()

	var mapped atomic.Value
	fakeRouter(t, ip, &mapped)
	ctx, cancel := context.WithTimeout(context.Background(), 6*time.Second)
	defer cancel()
	addr, closePort, ok := openPort(ctx, 4242, gatewaysFrom(ctx, []netip.Addr{ip}))
	if !ok {
		t.Fatal("the router was not found")
	}
	defer closePort()
	if addr.String() != "8.8.4.4:4242" {
		t.Errorf("open at %v", addr)
	}
	if body, _ := mapped.Load().(string); !strings.Contains(body, "<NewInternalClient>"+ip.String()+"<") {
		t.Errorf("the port leads to the wrong machine: %s", body)
	}
}
