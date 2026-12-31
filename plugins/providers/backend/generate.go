package main

//go:generate sh -c "go run github.com/Tangerg/flame/sdk/go/cmd/flame-sdk contract model-provider | go run github.com/Tangerg/flame/sdk/go/cmd/flame-sdk feature --feature - --out ../package/io.github.tangerg.flame/contracts --ts ../package/io.github.tangerg.flame/contracts"

//go:generate go test -run ^TestPublishedProviderScopes$ -write-provider-scopes
