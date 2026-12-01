package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"regexp"
	"slices"

	lbug "github.com/LadybugDB/go-ladybug"
)

var tableIdentifier = regexp.MustCompile("^[A-Za-z][A-Za-z0-9_]*$")

// Compare all logical data in the two quiescent pilot graphs. The engine
// may rewrite a database image at checkpoint even when its rows did not change.
func inspectBehaviorSnapshot(path string) {
	config := lbug.DefaultSystemConfig()
	config.ReadOnly = true
	db, err := lbug.OpenDatabase(path, config)
	if db != nil {
		defer db.Close()
	}
	check(err)
	connection, err := lbug.OpenConnection(db)
	if connection != nil {
		defer connection.Close()
	}
	check(err)
	read := func(statement string) [][]any {
		res, err := connection.Query(statement)
		check(err)
		defer res.Close()
		rows := [][]any{}
		for res.HasNext() {
			tuple, err := res.Next()
			check(err)
			row, err := tuple.GetAsSlice()
			tuple.Close()
			check(err)
			rows = append(rows, row)
		}
		return rows
	}
	type table struct {
		Name string `json:"name"`
		Kind string `json:"kind"`
		Rows int    `json:"rows"`
		Hash string `json:"sha256"`
	}
	data := []table{}
	for _, schema := range read("CALL show_tables() RETURN name,type ORDER BY name;") {
		name, kind := schema[0].(string), schema[1].(string)
		require(tableIdentifier.MatchString(name), "unexpected table name %q", name)
		var rows [][]any
		switch kind {
		case "NODE":
			rows = read("MATCH (n:" + name + ") RETURN n;")
		case "REL":
			rows = read("MATCH (src)-[r:" + name + "]->(dst) RETURN src,r,dst;")
		default:
			fail("unexpected table type %q", kind)
		}
		ordered := make([]string, 0, len(rows))
		for _, row := range rows {
			value, err := json.Marshal(row)
			check(err)
			ordered = append(ordered, string(value))
		}
		slices.Sort(ordered)
		material, err := json.Marshal(ordered)
		check(err)
		sum := sha256.Sum256(material)
		data = append(data, table{Name: name, Kind: kind, Rows: len(rows), Hash: hex.EncodeToString(sum[:])})
	}
	check(json.NewEncoder(os.Stdout).Encode(data))
}
