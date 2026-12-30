package main

import (
	"bufio"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

type App struct {
	ID, Name, Class, Exec string
	Names                 []string
}

func dataDirs() []string {
	home := os.Getenv("XDG_DATA_HOME")
	if home == "" {
		h, _ := os.UserHomeDir()
		home = filepath.Join(h, ".local/share")
	}
	dirs := os.Getenv("XDG_DATA_DIRS")
	if dirs == "" {
		dirs = "/usr/local/share:/usr/share"
	}
	return append([]string{home}, filepath.SplitList(dirs)...)
}

// findApps reads what Plasma's menu shows.
func findApps(dirs []string) (apps []App) {
	seen := map[string]bool{}
	for _, dir := range dirs {
		root := filepath.Join(dir, "applications")
		_ = filepath.WalkDir(root, func(p string, e os.DirEntry, err error) error {
			if err != nil || e.IsDir() || filepath.Ext(p) != ".desktop" {
				return nil
			}
			rel, _ := filepath.Rel(root, p)
			id := strings.ReplaceAll(strings.TrimSuffix(rel, ".desktop"), "/", "-")
			if !seen[id] { // the user's own file replaces the system's, even to hide it
				seen[id] = true
				if a, ok := readApp(p, id); ok {
					apps = append(apps, a)
				}
			}
			return nil
		})
	}
	return
}

func readApp(path, id string) (App, bool) {
	f, err := os.Open(path)
	if err != nil {
		return App{}, false
	}
	defer f.Close()
	kv, in := map[string]string{}, false
	sc := bufio.NewScanner(f)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "[") {
			if in {
				break
			}
			in = line == "[Desktop Entry]"
		} else if k, v, ok := strings.Cut(line, "="); in && ok {
			kv[strings.TrimSpace(k)] = strings.TrimSpace(v)
		}
	}
	kde := func(k string) bool { return strings.Contains(";"+kv[k]+";", ";KDE;") }
	if kv["Type"] != "Application" || kv["NoDisplay"] == "true" || kv["Hidden"] == "true" || kv["Exec"] == "" || kv["OnlyShowIn"] != "" && !kde("OnlyShowIn") || kde("NotShowIn") {
		return App{}, false
	}
	if try := kv["TryExec"]; try != "" {
		if _, err := exec.LookPath(try); err != nil {
			return App{}, false
		}
	}
	a := App{ID: id, Name: kv["Name"], Class: kv["StartupWMClass"], Exec: filepath.Base(strings.Trim(strings.Fields(kv["Exec"])[0], `"`))}
	if n := kv["Name[es]"]; n != "" {
		a.Name = n
	}
	a.Names = []string{a.Name, kv["Name"], kv["GenericName[es]"], kv["GenericName"], a.Exec}
	return a, a.Name != ""
}

// match picks the app that was meant. The user's own names go first.
func match(said string, apps []App, own map[string]string) (App, bool) {
	for name, id := range own {
		if score(said, name) == 1 {
			for _, a := range apps {
				if strings.EqualFold(a.ID, id) {
					return a, true
				}
			}
		}
	}
	best, top := App{}, .78
	for _, a := range apps {
		for i, n := range a.Names {
			s := score(said, n)
			if i > 1 { // what kind of program it is counts a little less than its name
				s -= .04
			}
			if s > top {
				best, top = a, s
			}
		}
	}
	return best, best.ID != ""
}

// windowNames are the ways its windows may be called, in small letters.
func (a App) windowNames() []string {
	id := strings.ToLower(a.ID)
	out := []string{id, id[strings.LastIndex(id, ".")+1:]}
	if a.Class != "" {
		out = append(out, strings.ToLower(a.Class))
	}
	switch a.Exec { // these start many different programs
	case "env", "sh", "bash", "python", "python3", "flatpak", "java", "electron", "steam", "wine", "gapplication":
	default:
		out = append(out, strings.ToLower(a.Exec))
	}
	return out
}
