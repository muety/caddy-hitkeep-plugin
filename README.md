[![Go](https://github.com/muety/caddy-hitkeep-plugin/workflows/Go/badge.svg)](https://github.com/muety/caddy-hitkeep-plugin/actions)

# caddy-hitkeep-plugin

A Caddy v2 plugin to track requests in [HitKeep](https://hitkeep.com) from the server side. Inspired by [caddy-plausible-plugin](https://github.com/muety/caddy-plausible-plugin).

The plugin uses HitKeep's [server-side pageview ingest endpoint](https://hitkeep.com/api/operations/apiingestserverpageview/) (`POST /api/ingest/server/pageview`), which expects a Bearer-token-authenticated, server-to-server request. You will need an API client / personal access token with the `site.manage_data` scope for the site you want to track.

## Usage
```
hitkeep [<matcher>] {
    api_key <your-api-token>
    domain_name <your-site-domain>
    base_url <alternative-api-url>
}
```

* `api_key` (required): Bearer token used to authenticate against the HitKeep ingest endpoint (can be loaded from envrionment like `api_key {env.HITKEEP_API_KEY}`).
* `domain_name` (optional): The domain of a site you have configured in HitKeep in case you want to override the tracked request's actual URL.
* `base_url` (optional): Defaults to `https://cloud.hitkeep.eu`. Point it at your self-hosted instance if you run one.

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
        api_key {env.HITKEEP_API_KEY}
        domain_name muetsch.io
    }

    file_server
}
```

## Limitations

Be aware though that server-side tracking cannot see everything the browser / JS-based tracker can:

* No viewport / screen size, so device classification (mobile, desktop, tablet) is missing
* Only HTTP requests are seen: SPA route changes are missed, and API / prefetch requests may be counted if the matcher is too broad
* No custom events, event-based goals / funnels, web vitals, or visible time
* Sessions use a per-day hash instead of HitKeep's 30-minute inactivity sessions, which affects visitor and session metrics
* UTM and QR attribution only apply to requests that carry them in the URL

## Development
### Build
```bash
xcaddy build --with github.com/muety/caddy-hitkeep-plugin=.
```

## License
Apache 2.0
