package bootstrap

import (
	"github.com/Tangerg/flame/sdk/go/identity"
	"github.com/google/uuid"
)

func newSessionID() identity.SessionID {
	return mustIdentity(identity.NewSession(uuid.NewString()))
}

func mustIdentity[ID any](id ID, err error) ID {
	if err != nil {
		panic(err)
	}
	return id
}

func newProjectID() identity.ProjectID {
	return mustIdentity(identity.NewProject(uuid.NewString()))
}
