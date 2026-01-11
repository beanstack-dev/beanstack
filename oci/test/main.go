package main

import (
	"beanstack/oci"
	"fmt"
)

func main() {
	runtime := oci.NewRuncRuntime("crun")
	state, err := runtime.State("foobar")
	if err != nil {
		panic(err)
	}

	fmt.Printf("%v\n", state)
}
