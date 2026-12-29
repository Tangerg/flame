package main

import "github.com/Tangerg/flame/sdk/go/plugin/backend"

const toolSummary = "Create and manage recurring schedules that start new agent sessions automatically."

func main() { backend.Main(newUnit) }
