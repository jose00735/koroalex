package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/goccy/go-yaml"
)

// What the window's step by step for the private skill needs to know and to do.

// guideSteps are those that happen on Amazon's pages, where only the user can tell that they are done.
var guideSteps = []string{"account", "create", "model", "endpoint", "test"}

func (j *Journal) guide() []string {
	b, _ := os.ReadFile(j.file("guide"))
	return slices.DeleteFunc(strings.Fields(string(b)), func(s string) bool { return !slices.Contains(guideSteps, s) })
}

// mark ticks a step, or takes the tick away.
func (j *Journal) mark(step string) error {
	if !slices.Contains(guideSteps, step) {
		return fmt.Errorf("no existe el paso %q", step)
	}
	done := j.guide()
	if i := slices.Index(done, step); i >= 0 {
		done = slices.Delete(done, i, i+1)
	} else {
		done = append(done, step)
	}
	if err := os.MkdirAll(j.Dir, 0o700); err != nil {
		return err
	}
	return os.WriteFile(j.file("guide"), []byte(strings.Join(done, " ")+"\n"), 0o600)
}

var (
	skillID   = regexp.MustCompile(`^amzn1\.ask\.skill\.[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)
	skillLine = regexp.MustCompile(`(?m)^(skill:[^\n]*\n(?:(?:[ \t]+[^\n]*)?\n)*?[ \t]+id:)[^\n#]*?([ \t]+#[^\n]*)?$`)
)

// withSkill puts the id in the settings and leaves everything else, comments too, as it was.
func withSkill(settings []byte, id string) ([]byte, error) {
	id = strings.TrimSpace(id)
	if !skillID.MatchString(id) {
		return nil, errors.New("Eso no es el id de una skill. Empieza por amzn1.ask.skill. y termina en letras y números con guiones.")
	}
	var out []byte
	if m := skillLine.FindSubmatchIndex(settings); m != nil {
		out = append(out, settings[:m[3]]...)
		out = append(out, ` "`+id+`"`...)
		if m[4] >= 0 {
			out = append(out, settings[m[4]:m[5]]...)
		}
		out = append(out, settings[m[1]:]...)
	} else if !regexp.MustCompile(`(?m)^skill:`).Match(settings) {
		out = append(bytes.TrimRight(settings, "\n"), "\n\nskill:\n  id: \""+id+"\"\n"...)
	} else {
		out = regexp.MustCompile(`(?m)^skill:[^\n]*$`).ReplaceAll(settings, []byte("$0\n  id: \""+id+"\""))
	}
	var c Config
	if err := yaml.UnmarshalWithOptions(out, &c, yaml.Strict()); err != nil || c.Skill.ID != id {
		return nil, fmt.Errorf("No pude guardarlo sin dañar la configuración. Escríbelo tú en %s, en skill: id:", configFile())
	}
	return out, nil
}

func saveSkill(id string) error {
	file := configFile()
	b, err := os.ReadFile(file)
	if err != nil {
		return err
	}
	out, err := withSkill(b, id)
	if err != nil {
		return err
	}
	if err := os.WriteFile(file+".new", out, 0o600); err != nil {
		return err
	}
	return os.Rename(file+".new", file)
}

// tunnel is what Tailscale says about the way from the internet to the skill's port.
type tunnel struct {
	Installed bool   `json:"installed"`
	Login     bool   `json:"login"`
	Open      bool   `json:"open"`
	Address   string `json:"address"`
}

func lookTunnel(port int) (t tunnel) {
	if _, err := exec.LookPath("tailscale"); err != nil {
		return
	}
	t.Installed = true
	ask := func(into any, args ...string) bool {
		ctx, stop := context.WithTimeout(context.Background(), 2*time.Second)
		defer stop()
		b, err := exec.CommandContext(ctx, "tailscale", args...).Output()
		return err == nil && json.Unmarshal(b, into) == nil
	}
	var s struct {
		BackendState string
		Self         struct{ DNSName string }
	}
	if !ask(&s, "status", "--json") || s.BackendState != "Running" {
		return
	}
	t.Login = true
	if s.Self.DNSName != "" {
		t.Address = "https://" + strings.TrimSuffix(s.Self.DNSName, ".")
	}
	var f struct {
		Web map[string]struct {
			Handlers map[string]struct{ Proxy string }
		}
		AllowFunnel map[string]bool
	}
	if ask(&f, "funnel", "status", "--json") {
		for host, web := range f.Web {
			if f.AllowFunnel[host] && strings.HasSuffix(host, ":443") && strings.HasSuffix(strings.TrimSuffix(web.Handlers["/"].Proxy, "/"), fmt.Sprintf(":%d", port)) {
				t.Open, t.Address = true, "https://"+strings.TrimSuffix(host, ":443")
			}
		}
	}
	return
}
