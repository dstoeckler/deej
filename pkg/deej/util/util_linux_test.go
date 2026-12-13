package util

import (
	"bufio"
	"fmt"
	"io"
	"net"
	"path/filepath"
	"reflect"
	"testing"
)

func TestNiriReportsFocusedAppID(t *testing.T) {
	socket := filepath.Join(t.TempDir(), "niri.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	defer listener.Close()
	t.Setenv("NIRI_SOCKET", socket)
	server := make(chan error, 1)
	go func() {
		conn, err := listener.Accept()
		if err != nil {
			server <- err
			return
		}
		defer conn.Close()
		request, err := bufio.NewReader(conn).ReadString('\n')
		if err != nil || request != "\"FocusedWindow\"\n" {
			server <- fmt.Errorf("unexpected niri request %q, error %v", request, err)
			return
		}
		_, err = io.WriteString(conn, `{"Ok":{"FocusedWindow":{"app_id":"org.example.Player","pid":null}}}`)
		server <- err
	}()

	names, err := getCurrentWindowProcessNames()
	if err != nil || !reflect.DeepEqual(names, []string{"org.example.Player"}) {
		t.Fatalf("focused names = %v, error = %v", names, err)
	}
	if err := <-server; err != nil {
		t.Fatal(err)
	}
}
