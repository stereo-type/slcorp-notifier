package main

import (
	"fmt"
	"log"

	"ariga.io/atlas-provider-gorm/gormschema"

	"remarka/internal/modules/users"
)

func main() {
	stmts, err := gormschema.New("postgres").Load(&users.User{})
	if err != nil {
		log.Fatalf("load gorm schema: %v", err)
	}
	fmt.Print(stmts)
}
