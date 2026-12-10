package app

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"

	"poe2filter/internal/engine"
	"poe2filter/internal/profileclient"
	"poe2filter/internal/publicprofile"
)

func profileTestApp(t *testing.T, h http.HandlerFunc) (*AppService, string) {
	t.Helper()
	srv := httptest.NewServer(h)
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	app := &AppService{eng: engine.New(engine.Options{Dir: dir})}
	client := profileclient.New(dir)
	client.Base = srv.URL
	app.profiles = &PublicProfileService{eng: app.eng, client: client, eventOutput: app}
	return app, dir
}

func TestDeleteProfileRetriesRemoteRemoval(t *testing.T) {
	for _, kind := range []string{"published", "followed"} {
		t.Run(kind, func(t *testing.T) {
			const id = "test-profile"
			path := "/v1/profiles/" + id
			if kind == "followed" {
				path += "/follow"
			}
			var calls atomic.Int32
			attempted := make(chan struct{})
			app, _ := profileTestApp(t, func(w http.ResponseWriter, r *http.Request) {
				switch {
				case r.URL.Path == "/v1/installs":
					fmt.Fprint(w, `{"key":"test-install"}`)
				case r.Method == "DELETE" && r.URL.Path == path:
					if calls.Add(1) == 1 {
						http.Error(w, "offline", 503)
						close(attempted)
						return
					}
					w.WriteHeader(404)
					fmt.Fprint(w, `{"error":"not_found"}`)
				default:
					t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
					w.WriteHeader(400)
				}
			})
			name := app.eng.Profiles()[0].Name
			if kind == "published" {
				if err := app.eng.SaveProfileAs("Active"); err != nil {
					t.Fatal(err)
				}
				if err := app.eng.SetPublicID(name, id); err != nil {
					t.Fatal(err)
				}
			} else {
				doc, _ := publicprofile.FromConfig(app.eng.Config())
				var err error
				name, err = app.eng.AddFollowed(publicprofile.Listing{ID: id, Name: "Follow", Author: "Author", Version: 1}, doc)
				if err != nil {
					t.Fatal(err)
				}
			}
			_, err := app.DeleteProfile(name)
			select {
			case <-attempted:
			case <-time.After(5 * time.Second):
				t.Fatal("remote deletion not attempted")
			}
			if err == nil || len(app.eng.Profiles()) != 2 {
				t.Fatal("failed remote removal must return an error and preserve the profile for retry")
			}
			if _, err = app.DeleteProfile(name); err != nil || len(app.eng.Profiles()) != 1 || calls.Load() != 2 {
				t.Fatalf("retry failed: %v, %d calls", err, calls.Load())
			}
		})
	}
}

func TestFollowedVisibilityTransitions(t *testing.T) {
	const id = "test-profile"
	var visible atomic.Bool
	app, dir := profileTestApp(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/versions" {
			t.Errorf("unexpected request %s", r.URL.Path)
			w.WriteHeader(400)
			return
		}
		if visible.Load() {
			fmt.Fprint(w, `{"versions":{"test-profile":1}}`)
		} else {
			fmt.Fprint(w, `{"versions":{}}`)
		}
	})
	doc, _ := publicprofile.FromConfig(app.eng.Config())
	_, err := app.eng.AddFollowed(publicprofile.Listing{ID: id, Name: "Follow", Author: "Author", Version: 1}, doc)
	if err != nil {
		t.Fatal(err)
	}
	if err = app.eng.SetFollowCounted(id); err != nil {
		t.Fatal(err)
	}
	app.profiles.checkFollowed(context.Background())
	if !app.eng.Profiles()[1].Follow.Gone {
		t.Fatal("missing profile not marked gone")
	}
	path := filepath.Join(dir, "profiles.json")
	for _, present := range []bool{false, true} {
		visible.Store(present)
		if present {
			app.profiles.checkFollowed(context.Background())
			if app.eng.Profiles()[1].Follow.Gone {
				t.Error("restored profile at the same version still marked gone")
			}
		}
		stamp := time.Unix(1000000000, 0)
		if err = os.Chtimes(path, stamp, stamp); err != nil {
			t.Fatal(err)
		}
		app.profiles.checkFollowed(context.Background())
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if !info.ModTime().Equal(stamp) {
			t.Errorf("unchanged visibility (present=%v) rewrote profiles.json", present)
		}
	}
}
