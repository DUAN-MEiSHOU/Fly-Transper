package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"syscall"
	"time"
	"unsafe"
)

type pairing struct {
	path, invite, boot string
	paired             bool
}
type blob struct {
	size uint32
	data *byte
}

// DPAPI user scope. Do not fall back to storing plaintext.
func protect(input []byte, decrypt bool) ([]byte, error) {
	if len(input) == 0 || len(input) > 4096 {
		return nil, errors.New("invalid pairing size")
	}
	proc := "CryptProtectData"
	if decrypt {
		proc = "CryptUnprotectData"
	}
	in := blob{uint32(len(input)), &input[0]}
	var out blob
	ok, _, err := syscall.NewLazyDLL("crypt32.dll").NewProc(proc).Call(uintptr(unsafe.Pointer(&in)), 0, 0, 0, 0, 1, uintptr(unsafe.Pointer(&out)))
	runtime.KeepAlive(input)
	if ok == 0 {
		return nil, err
	}
	defer kernel32.NewProc("LocalFree").Call(uintptr(unsafe.Pointer(out.data)))
	return append([]byte(nil), unsafe.Slice(out.data, out.size)...), nil
}
func mac(k, msg string) string {
	h := hmac.New(sha256.New, []byte(k))
	h.Write([]byte(msg))
	return hex.EncodeToString(h.Sum(nil))
}
func (s *room) loadPair(path string) error {
	s.pairing = pairing{path: path, boot: secret(), invite: secret()}
	s.key = ""
	raw, err := os.ReadFile(path)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return err
	}
	root, err := protect(raw, true)
	if err != nil || len(root) != 64 {
		return errors.New("invalid pairing")
	}
	s.key = mac(string(root), "session:"+s.boot)
	s.paired = true
	s.invite = ""
	return nil
}
func (s *room) persist(root string) error {
	data, err := protect([]byte(root), false)
	if err != nil {
		return err
	}
	dir := filepath.Dir(s.path)
	if err = os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".pair-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	end := f.Close()
	if err != nil {
		return err
	}
	if end != nil {
		return end
	}
	return os.Rename(f.Name(), s.path)
}

// Caller owns the room lock. Only the first successful browser enrolls.
func (s *room) enroll(w http.ResponseWriter, r *http.Request) {
	id := r.Header.Get("X-Device")
	if s.paired || len(id) != 32 || s.invite == "" {
		w.WriteHeader(401)
		return
	}
	root := mac(s.invite, "device:"+id)
	proof := mac(root, "session:"+s.boot)
	if !hmac.Equal([]byte(proof), []byte(r.Header.Get("X-Key"))) {
		w.WriteHeader(401)
		return
	}
	if s.persist(root) != nil {
		w.WriteHeader(507)
		return
	}
	s.key = proof
	s.invite = ""
	s.paired = true
	s.signal()
	w.WriteHeader(204)
}
func (s *room) pairingRequest(w http.ResponseWriter, r *http.Request, pc bool) bool {
	if r.Method != "POST" {
		return false
	}
	switch r.URL.Path {
	case "/challenge":
		if pc {
			w.WriteHeader(403)
			return true
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"boot": s.boot, "paired": s.paired})
	case "/pair":
		if pc {
			w.WriteHeader(403)
			return true
		}
		s.enroll(w, r)
	case "/forget":
		if !pc || r.Header.Get("X-Key") != s.admin {
			w.WriteHeader(403)
			return true
		}
		if err := os.Remove(s.path); err != nil && !os.IsNotExist(err) {
			w.WriteHeader(500)
			return true
		}
		if s.paired {
			// Keep in-flight reservations separate. Old uploads cannot commit
			// after the boot identifier changes.
			for _, x := range s.items {
				s.used -= x.Size
				if x.Name != "" {
					os.Remove(filepath.Join(s.dir, x.ID))
				}
			}
			s.items = nil
			s.rev++
		}
		s.paired = false
		s.invite = secret()
		s.boot = secret()
		s.key = ""
		s.phone = time.Time{}
		s.disableShortcut()
		s.signal()
		w.WriteHeader(204)
	default:
		return false
	}
	return true
}
