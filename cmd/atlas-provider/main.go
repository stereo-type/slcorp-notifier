package main

import (
	"fmt"
	"log"

	"ariga.io/atlas-provider-gorm/gormschema"
)

func main() {
	// Add GORM model pointers here when domain modules are introduced.
	// Example: gormschema.New("postgres").Load(&models.Tenant{}, &models.User{})
	stmts, err := gormschema.New("postgres").Load()
	if err != nil {
		log.Fatalf("load gorm schema: %v", err)
	}
	fmt.Print(stmts)
}
