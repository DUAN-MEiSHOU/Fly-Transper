package main

import (
	"encoding/json"
	"net/http/httptest"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestLaunch(t *testing.T) {
	name := "Local\\FlyTest." + secret()
	event, first := claimSession(name)
	if event == 0 || !first {
		t.Fatal("first launch")
	}
	defer syscall.CloseHandle(event)
	if _, again := claimSession(name); again {
		t.Fatal("duplicate room")
	}
	if status, err := syscall.WaitForSingleObject(event, 500); err != nil || status != 0 {
		t.Fatal("no reopen event")
	}
}

func TestIncrement(t *testing.T) {
	s := &room{local: "127.0.0.1:8888", admin: "test", key: "phone", remote: "192.168.1.2:8888", changed: make(chan struct{}), done: make(chan struct{}), pc: time.Now(), phone: time.Now()}
	s.add(item{ID: "a", Text: "first"})
	done := make(chan string)
	go func() {
		r := httptest.NewRequest("POST", "http://"+s.remote+"/state?rev=1&wait=1&online=true", nil)
		r.Header.Set("X-Key", "phone")
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		done <- w.Body.String()
	}()
	time.Sleep(50 * time.Millisecond)
	select {
	case <-done:
		t.Fatal("returned before update")
	default:
	}
	s.Lock()
	s.add(item{ID: "b", Text: "next"})
	s.Unlock()
	select {
	case reply := <-done:
		var v struct {
			Items []item
			IDs   []string
		}
		if json.Unmarshal([]byte(reply), &v) != nil || len(v.Items) != 1 || v.Items[0].Text != "next" || len(v.IDs) != 2 || strings.Contains(reply, "first") {
			t.Fatal(reply)
		}
	case <-time.After(time.Second):
		t.Fatal("missed update")
	}
}

func TestPairingLifecycle(t *testing.T) {
	path := t.TempDir() + "\\pair.dat"
	makeRoom := func() *room {
		s := &room{local: "127.0.0.1:54321", remote: "192.168.1.2:43827", admin: secret(), changed: make(chan struct{}), done: make(chan struct{}), dir: t.TempDir()}
		if err := s.loadPair(path); err != nil {
			t.Fatal(err)
		}
		return s
	}
	call := func(s *room, pc bool, path, key, id string) *httptest.ResponseRecorder {
		host := s.remote
		if pc {
			host = s.local
		}
		r := httptest.NewRequest("POST", "http://"+host+path, nil)
		if pc {
			r.RemoteAddr = "127.0.0.1:55432"
		}
		r.Header.Set("X-Key", key)
		r.Header.Set("X-Device", id)
		w := httptest.NewRecorder()
		s.ServeHTTP(w, r)
		return w
	}
	s := makeRoom()
	id := secret()
	root := mac(s.invite, "device:"+id)
	k := mac(root, "session:"+s.boot)
	if call(s, false, "/state", "", "").Code != 401 || call(s, false, "/pair", secret(), id).Code != 401 {
		t.Fatal("unpaired access")
	}
	if call(s, false, "/pair", k, id).Code != 204 || call(s, false, "/pair", k, id).Code != 401 {
		t.Fatal("single enrollment")
	}
	if call(s, false, "/forget", k, id).Code != 403 {
		t.Fatal("phone cannot unpair")
	}
	s = makeRoom()
	if call(s, false, "/state", k, id).Code != 401 {
		t.Fatal("stale key")
	}
	k = mac(root, "session:"+s.boot)
	if call(s, false, "/state", k, id).Code != 200 {
		t.Fatal("restore")
	}
	s.pc = time.Now()
	s.add(item{ID: "test", Text: "private"})
	done := make(chan int, 1)
	go func() { done <- call(s, false, "/state?rev=1&online=true&wait=1", k, id).Code }()
	time.Sleep(60 * time.Millisecond)
	if call(s, true, "/forget", s.admin, "").Code != 204 {
		t.Fatal("forget")
	}
	select {
	case status := <-done:
		if status != 401 {
			t.Fatal("revocation did not invalidate waiting request")
		}
	case <-time.After(time.Second):
		t.Fatal("revocation timeout")
	}
	if len(s.items) > 0 || call(s, false, "/state", k, id).Code != 401 || makeRoom().paired {
		t.Fatal("retained state")
	}
}

func TestTrayLifecycle(t *testing.T) {
	if testing.Short() || os.Getenv("FLY_TEST_TRAY") != "1" {
		t.Skip("interactive Windows desktop required")
	}
	r := &room{done: make(chan struct{})}
	ready := make(chan bool, 1)
	finished := make(chan struct{})
	go func() { defer close(finished); r.tray("about:blank", ready) }()
	defer r.stop()
	select {
	case ok := <-ready:
		if !ok {
			t.Fatal("notification icon registration failed")
		}
	case <-time.After(4 * time.Second):
		t.Fatal("registration timed out")
	}
	r.stop()
	select {
	case <-finished:
	case <-time.After(3 * time.Second):
		t.Fatal("tray did not exit")
	}
}
