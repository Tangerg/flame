package main

import "github.com/Tangerg/flame/sdk/go/plugin/backend"

const toolSummary = "Remember and recall facts, decisions and preferences across sessions."

func main() { backend.Main(newUnit) }
