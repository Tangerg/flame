package main

//go:generate sh -c "go run ./cmd/contracts | go run github.com/Tangerg/flame/packages/go-sdk/cmd/flame-sdk feature --feature - --out ../package/io.github.tangerg.flame/contracts --ts ../package/io.github.tangerg.flame/contracts"
//go:generate sh -c "go run ./cmd/contracts title | go run github.com/Tangerg/flame/packages/go-sdk/cmd/flame-sdk feature --feature - --out ../package/io.github.tangerg.flame/title-contract"
//go:generate sh -c "go run ./cmd/contracts compaction | go run github.com/Tangerg/flame/packages/go-sdk/cmd/flame-sdk feature --feature - --out ../package/io.github.tangerg.flame/compaction-contract"
