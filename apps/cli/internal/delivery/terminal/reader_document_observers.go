package terminal

type readerDocumentObserverToken struct {
	active bool
}

type readerDocumentObservers struct {
	subscriptions map[*readerDocumentObserverToken]func()
}

func (o *readerDocumentObservers) observe(observer func()) func() {
	if observer == nil {
		return func() {}
	}
	if o.subscriptions == nil {
		o.subscriptions = make(map[*readerDocumentObserverToken]func())
	}
	token := &readerDocumentObserverToken{active: true}
	o.subscriptions[token] = observer
	return func() {
		if !token.active {
			return
		}
		token.active = false
		delete(o.subscriptions, token)
	}
}

func (o *readerDocumentObservers) notify() {
	for token, observer := range o.subscriptions {
		if token.active {
			observer()
		}
	}
}
