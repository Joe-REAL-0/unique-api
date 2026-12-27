package output

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"sort"
	"strings"
	"text/tabwriter"
)

func Print(w io.Writer, data any, format, fields string) error {
	if fields != "" || format == "table" {
		raw, err := json.Marshal(data)
		if err != nil {
			return err
		}
		d := json.NewDecoder(bytes.NewReader(raw))
		d.UseNumber()
		data = nil
		if err = d.Decode(&data); err != nil {
			return err
		}
		rows, many := data.([]any)
		if !many {
			rows = []any{data}
		}
		if fields != "" {
			keys := strings.Split(fields, ",")
			for i, row := range rows {
				if obj, ok := row.(map[string]any); ok {
					m := map[string]any{}
					for _, k := range keys {
						k = strings.TrimSpace(k)
						if v, ok := obj[k]; ok {
							m[k] = v
						}
					}
					rows[i] = m
				}
			}
			if !many {
				data = rows[0]
			}
		}
		if format == "table" {
			return table(w, rows)
		}
	}
	e := json.NewEncoder(w)
	if format == "json" {
		e.SetIndent("", "  ")
	}
	return e.Encode(map[string]any{"ok": true, "data": data})
}

func table(w io.Writer, rows []any) error {
	t := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
	seen := map[string]bool{}
	var keys []string
	for i, row := range rows {
		obj, ok := row.(map[string]any)
		if !ok {
			obj = map[string]any{"value": row}
			rows[i] = obj
		}
		for k := range obj {
			if !seen[k] {
				seen[k] = true
				keys = append(keys, k)
			}
		}
	}
	sort.Strings(keys)
	for _, k := range keys {
		fmt.Fprintf(t, "%q\t", k)
	}
	fmt.Fprintln(t)
	for _, row := range rows {
		for _, k := range keys {
			v, _ := json.Marshal(row.(map[string]any)[k])
			fmt.Fprintf(t, "%s\t", v)
		}
		fmt.Fprintln(t)
	}
	return t.Flush()
}
