package pantheon

import (
	"fmt"
	"io"
	"strings"

	"forgesites/internal/multisite"
)

// Multisite networks keep every subsite's domain in <prefix>blogs and
// <prefix>site, without "//" in front, so search-replace alone doesn't move
// them: these update those tables first (see internal/multisite).

// networkDomains lists a network's main domain and its subsites' domains,
// nil when the database has no network tables.
func networkDomains(client, pass string, args []string, db, prefix string) (string, []string, error) {
	if !multisite.ValidPrefix(prefix) {
		return "", nil, fmt.Errorf("odd table prefix %q", prefix)
	}
	var out strings.Builder
	q := fmt.Sprintf("SELECT domain FROM `%ssite` ORDER BY id LIMIT 1; SELECT DISTINCT domain FROM `%sblogs`;", prefix, prefix)
	if err := runDB(client, pass, nil, &out, append(args, "-N", "-B", "-e", q, db)...); err != nil {
		if strings.Contains(err.Error(), "doesn't exist") {
			return "", nil, nil // not a network
		}
		return "", nil, err
	}
	lines := strings.Fields(out.String())
	if len(lines) == 0 {
		return "", nil, nil
	}
	return lines[0], lines, nil
}

// pullNetwork moves a freshly imported network to the local domain and
// returns the domain pairs it moved (nil when it isn't a network).
func pullNetwork(w io.Writer, l Local) ([][2]string, error) {
	ms := multisite.Read(l.Dir)
	host, port := splitHost(l.DBHost)
	args := dbArgs(host, port, l.DBUser)
	main, domains, err := networkDomains(l.DBClient, l.DBPass, args, l.DB, ms.Prefix)
	if err != nil || main == "" {
		return nil, err
	}
	pairs := multisite.Pairs(domains, func(d string) string { return multisite.ToLocal(d, main, l.Domain) })
	fmt.Fprintf(w, "== Multisite network: %d site%s, moving them to *.%s\n", len(domains)-1, map[bool]string{true: "", false: "s"}[len(domains) == 2], l.Domain)
	for _, p := range pairs {
		fmt.Fprintf(w, "   %s -> %s\n", p[0], p[1])
	}
	if len(pairs) == 0 {
		return [][2]string{}, nil
	}
	if err := runDB(l.DBClient, l.DBPass, nil, nil, append(args, "-e", multisite.DomainSQL(ms.Prefix, pairs), l.DB)...); err != nil {
		return nil, err
	}
	return pairs, nil
}

// pushNetwork moves a network just copied to an environment from the local
// domain to the environment's, and returns the pairs (nil when the local
// site isn't a network).
func pushNetwork(w io.Writer, l Local, c Conn, target string) ([][2]string, error) {
	ms := multisite.Read(l.Dir)
	host, port := splitHost(l.DBHost)
	main, domains, err := networkDomains(l.DBClient, l.DBPass, dbArgs(host, port, l.DBUser), l.DB, ms.Prefix)
	if err != nil || main == "" {
		return nil, err
	}
	pairs := multisite.Pairs(domains, func(d string) string { return multisite.ToRemote(d, l.Domain, target) })
	fmt.Fprintf(w, "== Multisite network: moving it to %s\n", target)
	for _, p := range pairs {
		fmt.Fprintf(w, "   %s -> %s\n", p[0], p[1])
	}
	if len(pairs) > 0 {
		if err := runDB(l.DBClient, c.DBPass, nil, nil, append(dbArgs(c.DBHost, c.DBPort, c.DBUser), "-e", multisite.DomainSQL(ms.Prefix, pairs), c.DB)...); err != nil {
			return nil, err
		}
	}
	return pairs, nil
}
