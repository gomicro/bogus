package bogus_test

import (
	"fmt"
	"io"
	"net"
	"net/http"

	"github.com/gomicro/bogus"
)

func ExampleBogus() {
	server := bogus.New()
	defer server.Close()

	server.AddPath("/hello").
		SetMethods(http.MethodGet).
		SetPayload([]byte("hello"))
	host, port := server.HostPort()
	address := "http://" + net.JoinHostPort(host, port) + "/hello"

	resp, err := http.Get(address)
	if err != nil {
		panic(err)
	}
	defer func() {
		err := resp.Body.Close()
		if err != nil {
			panic(err)
		}
	}()

	body, err := io.ReadAll(resp.Body)
	if err != nil {
		panic(err)
	}

	fmt.Println(string(body))
	fmt.Println(server.Hits())
	// Output:
	// hello
	// 1
}
