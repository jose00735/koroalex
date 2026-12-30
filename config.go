package main

import (
	_ "embed"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/goccy/go-yaml"
)

//go:embed config.yaml
var defaults []byte

// Device is something Alexa sees as a lamp: on, off, and a level.
type Device struct {
	Name    string `yaml:"name"`
	On      string `yaml:"on"`
	Off     string `yaml:"off"`
	Level   string `yaml:"level"`   // an order with {} where the percentage goes
	Speaker string `yaml:"speaker"` // instead of the three: volume and mute of this speaker
	SayOn   string `yaml:"say_on"`  // what to call it in a routine of the Alexa app; only the window's guide uses these
	SayOff  string `yaml:"say_off"`
	Keep    bool   `yaml:"keep"`  // offer it also when the skill can do the same
	Alone   bool   `yaml:"alone"` // turns the PC off: not when Alexa switches several things at once, and only with power
}

type Config struct {
	Apps     map[string]string `yaml:"apps"`
	Sites    map[string]string `yaml:"sites"`
	Speakers map[string]string `yaml:"speakers"`
	Power    bool              `yaml:"power"`
	Devices  []Device          `yaml:"devices"`
	Echo     struct {
		Port  int      `yaml:"port"`
		Allow []string `yaml:"allow"`
	} `yaml:"echo"`
	Skill struct {
		ID     string `yaml:"id"`
		Port   int    `yaml:"port"`
		Name   string `yaml:"name"`
		Locale string `yaml:"locale"`
	} `yaml:"skill"`
	Left []string `yaml:"-"` // devices that were left to the skill
}

// withoutPower takes the things away that would only answer that they are turned off.
func (c *Config) withoutPower() {
	if !c.Power {
		c.Devices = slices.DeleteFunc(c.Devices, func(d Device) bool { return d.Alone })
	}
}

// leaveToSkill takes away the devices that only stand for a film order. With the skill there is a natural
// way to ask for those, and a lamp called "Final" or "Capítulo" only catches sentences not meant for it.
func (c *Config) leaveToSkill() {
	if c.Skill.ID == "" {
		return
	}
	c.Devices = slices.DeleteFunc(c.Devices, func(d Device) bool {
		film := d.Speaker == "" && d.Level == "" && !d.Keep && d.On+d.Off != ""
		for _, order := range strings.Split(d.On+";"+d.Off, ";") {
			order = strings.TrimSpace(order)
			film = film && (order == "" || filmOrder.MatchString(natural(plain(order))))
		}
		if film {
			c.Left = append(c.Left, d.Name)
		}
		return film
	})
}

// not pausing and going on: those are worth a short name
var filmOrder = regexp.MustCompile(`^(?:para la pelicula|siguiente capitulo|capitulo anterior|(?:adelanta|retrocede|ve al minuto) .+|(?:pon|quita) los subtitulos|pon una pelicula|(?:(?:ve|vuelve) )?al? inicio|(?:pon|reproduce) algo de .+)$`)

func configFile() string {
	dir, err := os.UserConfigDir()
	if err != nil {
		dir = "."
	}
	return filepath.Join(dir, "koroalex", "config.yaml")
}

// loadConfig reads the user's file over the defaults, and leaves a copy to edit the first time.
func loadConfig() (c Config, err error) {
	defer func() { c.withoutPower(); c.leaveToSkill() }()
	if err := yaml.Unmarshal(defaults, &c); err != nil {
		return c, err
	}
	file := configFile()
	b, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		if err := os.MkdirAll(filepath.Dir(file), 0o700); err != nil {
			return c, err
		}
		return c, os.WriteFile(file, defaults, 0o600)
	}
	if err != nil {
		return c, err
	}
	c.Devices = nil // a shorter list in the file must stay shorter
	if err := yaml.UnmarshalWithOptions(b, &c, yaml.Strict()); err != nil {
		return c, fmt.Errorf("%s: %w", file, err)
	}
	return c, nil
}
