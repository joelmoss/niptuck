package cli

import (
	"fmt"
	"net/url"
)

type claimOut struct {
	Pattern string `json:"pattern"`
	Session struct {
		ID     string `json:"id"`
		Folder string `json:"folder"`
	} `json:"session"`
	Warnings []string `json:"warnings"`
}

// listClaims prints every claim: pattern, session and folder, one per line.
func listClaims(c *context, args []string) error {
	if len(args) != 0 {
		return usageError("usage: niptuck claims")
	}
	cl, err := c.connect()
	if err != nil {
		return err
	}
	var out struct{ Claims []claimOut }
	if err := cl.call("GET", "/claims", nil, &out); err != nil {
		return err
	}
	if len(out.Claims) == 0 {
		fmt.Fprintln(c.Stdout, "no claims")
	}
	for _, x := range out.Claims {
		fmt.Fprintf(c.Stdout, "%s  session %s in %s\n", x.Pattern, x.Session.ID, x.Session.Folder)
	}
	return nil
}

// release ends one of this session's claims, or all of them.
func release(c *context, args []string) error {
	if len(args) > 1 {
		return usageError("release takes one pattern at most")
	}
	if c.session == "" {
		return errNoSession
	}
	cl, err := c.connect()
	if err != nil {
		return err
	}
	path := "/claims"
	if len(args) == 1 {
		path += "?pattern=" + url.QueryEscape(args[0])
	}
	var out struct{ Released []string }
	if err := cl.call("DELETE", path, nil, &out); err != nil {
		return err
	}
	if len(out.Released) == 0 {
		fmt.Fprintln(c.Stdout, "no claims to release")
	}
	for _, p := range out.Released {
		fmt.Fprintf(c.Stdout, "released %s\n", p)
	}
	return nil
}
