package main

type packet struct {
	Button    int     `json:"button"`
	Document  uint64  `json:"document"`
	Buttons   int     `json:"buttons"`
	Count     int     `json:"count"`
	Scale     float64 `json:"scale"`
	Resume    string  `json:"resume"`
	Seq       uint64  `json:"seq"`
	Type      string  `json:"type"`
	Data      string  `json:"data"`
	Key       string  `json:"key"`
	URL       string  `json:"url"`
	Width     int     `json:"width"`
	Height    int     `json:"height"`
	X         float64 `json:"x"`
	Y         float64 `json:"y"`
	DX        float64 `json:"dx"`
	DY        float64 `json:"dy"`
	Modifiers int     `json:"modifiers"`
	Enabled   bool    `json:"enabled"`
}

type event struct {
	Document  uint64 `json:"document,omitempty"`
	Scope     string `json:"scope,omitempty"`
	Resume    string `json:"resume,omitempty"`
	Seq       uint64 `json:"seq,omitempty"`
	Type      string `json:"type"`
	Data      string `json:"data,omitempty"`
	Message   string `json:"message,omitempty"`
	Reference string `json:"reference,omitempty"`
	URL       string `json:"url,omitempty"`
	Title     string `json:"title,omitempty"`
	Width     int    `json:"width,omitempty"`
	Height    int    `json:"height,omitempty"`
	Back      bool   `json:"back,omitempty"`
	Forward   bool   `json:"forward,omitempty"`
}

func problem(err error) event { return event{Type: "error", Message: err.Error()} }
