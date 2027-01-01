package forbid

import (
	"os"
	"testing"
	"time"

	d "forbid/dep"
)

type wrapper struct{ *d.Client }

func TestForbidden(t *testing.T) {
	d.Connect()               // want `^call of forbid/dep.Connect: use a fake$`
	d.Register[int]()         // want `call of forbid/dep.Register: register in TestMain`
	(&d.Client{}).Close()     // want `call of \(\*forbid/dep.Client\).Close: keep the client open`
	wrapper{}.Close()         // want `keep the client open`
	d.Value{}.Reset()         // want `call of \(forbid/dep.Value\).Reset: make a new value`
	(&d.Cache[int]{}).Flush() // want `call of \(\*forbid/dep.Cache\).Flush: make a new cache`
	var s d.Store
	s.Drop()                // want `call of \(forbid/dep.Store\).Drop: use a new store`
	time.Sleep(time.Second) // want `call of time.Sleep: wait on a channel`
	_ = os.Setenv("A", "1") // want `^call of os.Setenv: use config.Load$`
}

func init() {
	d.Connect()
}

func TestMain(m *testing.M) {
	d.Connect()
	os.Exit(m.Run())
}
