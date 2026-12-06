# Turn navigation

`flame.turn-navigation` previews turns and jumps to their starting messages.
The installed component groups the captured text and derives its navigation
marks from the current transcript layout. At the transcript edges the current
mark identifies the first or latest turn. The markers use shared button targets
and name their prompts so they can be identified before jumping. The Host owns
the active transcript and applies each jump to the rendered Session that
supplied the input.
