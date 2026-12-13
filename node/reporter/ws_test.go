package reporter

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/gorilla/websocket"

	"github.com/LangYa466/Wolf-Monitor/node/collector"
)

func TestReporterAnswersHeartbeat(t *testing.T) {
	pong := make(chan string, 1)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		upgrader := websocket.Upgrader{}
		c, err := upgrader.Upgrade(w, r, nil)
		if err != nil {
			t.Error(err)
			return
		}
		defer c.Close()
		c.SetPongHandler(func(data string) error { pong <- data; return nil })
		if err := c.WriteMessage(websocket.PingMessage, []byte("heartbeat")); err != nil {
			t.Error(err)
			return
		}
		for {
			if _, _, err := c.NextReader(); err != nil {
				return
			}
		}
	}))
	defer s.Close()
	client := NewWS(s.URL, "", false)
	defer client.Close()
	if err := client.Send(collector.Report{}); err != nil {
		t.Fatal(err)
	}
	select {
	case data := <-pong:
		if data != "heartbeat" {
			t.Fatalf("wrong pong: %q", data)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("missing pong")
	}
}
