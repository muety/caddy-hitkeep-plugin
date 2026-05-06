[![Go](https://github.com/muety/caddy-hitkeep-plugin/workflows/Go/badge.svg)](https://github.com/muety/caddy-hitkeep-plugin/actions)

# caddy-hitkeep-plugin

A Caddy v2 plugin to track requests in [HitKeep](https://hitkeep.com) from the server side. Inspired by [caddy-plausible-plugin](https://github.com/muety/caddy-plausible-plugin).

## Usage
```
hitkeep [<matcher>] {
    domain_name <your-site-domain>
    base_url <alternative-api-url>
}
```

Both options are optional:

* `domain_name`: The domain of a site you have configured in HitKeep. It is sent as the hostname of the `Origin` header of the ingest request, which is how HitKeep matches the hit to a site. If omitted, the plugin derives it from the incoming request (`X-Forwarded-Host` if present, otherwise `Host`), which is convenient for multi-site setups but requires the request's host to match the domain configured in HitKeep.
* `base_url`: Defaults to `https://cloud.hitkeep.eu`. Point it at your self-hosted instance if you run one.

Because this directive does not come standard with Caddy, you need to [put the directive in order](https://caddyserver.com/docs/caddyfile/options). The correct place is up to you, but usually putting it near the end works if no other terminal directives match the same requests. It's common to pair a HitKeep handler with a `file_server`, so ordering it just before is often a good choice:

```
{
    order hitkeep before file_server
    order hitkeep before reverse_proxy
}
```

Alternatively, you may use `route` to order it the way you want. For example:

```
localhost
root * /srv
route {
    hitkeep * {
        [...]
    }
    file_server
}
```

### Example
Track all requests to HTML pages in HitKeep. You might want to extend the matcher regexp to also include `/` or, alternatively, match everything but assets (like `.css`, `.js`, ...) since usually you wouldn't want to track those.

```
{
    order hitkeep before file_server
}

http://localhost:8080 {
    @html path_regexp .*\.html$

    hitkeep @html {
        domain_name muetsch.io
    }

    file_server
}
```

### Notes
* Requests resulting in a `4xx`/`5xx` response are skipped.
* Common static assets (`.css`, `.js`, fonts, images, ...) are skipped.
* `session_id` is derived from a hash of the visitor's IP, user agent, your site's domain and the current day. Same visitor → same session for the day, no server-side state needed. `page_id` is generated freshly per pageview.
* UTM parameters are picked up from the request's query string. `Referer` and `Accept-Language` are forwarded as referrer and language. Viewport / screen dimensions cannot be obtained server-side and are omitted.

## Development
### Build
```bash
xcaddy build --with github.com/muety/caddy-hitkeep-plugin=.
```

## License
Apache 2.0
