<p align="center">
  <img src="./assets/favicon-rounded-1000x1000.png" width="75" height="75" alt="Veris Labs Logo" align="middle" />
  <img height="50" src="https://readme-typing-svg.herokuapp.com?font=Inter&weight=700&size=36&color=FFFFFF&center=true&vCenter=true&width=220&lines=verislabs.io&repeat=false&duration=2500" align="middle" />
</p>

<p align="center">
Official <b>Golang SDK</b> for Veris Labs.<br>
It provides a convenient way to interact with the Veris Labs API and perform various operations.<br>
For more information, navigate to <a href="https://docs.verislabs.io">docs.verislabs.io</a>.<br><br>
<b>This SDK is not yet in stable phase and follows v0.x.y versioning scheme.</b>
</p>

<p align="center">
  <a href="https://discord.gg/rhz5xcs5zK">
    <img src="https://dcbadge.limes.pink/api/server/https://discord.gg/rhz5xcs5zK" alt="Discord" />
  </a>
</p>

# Install

Simply run the following command to install the SDK:\
`go get github.com/veris-labs/veris-go`

# Usage

The main idea of this SDK is not to expose the API endpoints directly, but instead provide a set of *programmatic primitives* to reduce the boilerplate and make it **easier to consume the API**.\
The SDK is designed around the concept of a **"session"**, which covers entire flow - from getting homepage to posting the checkout. Single session primitive ensures **consistency** and makes it easier to use the API **without having to worry about the underlying details**.

## Client

In order to interact with the SDK you must first create a client.

```go
client := veris.NewClient("veris_apikey")
```

## Akamai BMP iOS

There are two flows. `AkamaiBMPIOSSolveSession` is the one-call flow: the API runs
the launch against the target through your proxy. `AkamaiBMPIOSSession` is the
legacy init/sensor flow: you fetch `/_bm/get_params` and the challenge yourself
and post them for each sensor.

### One-call solve

`AkamaiBMPIOSSolveSession` returns the stateful session and does not make a
request; configure it with the `With` methods before the first `Solve`. Each
`Solve` makes one charged request and returns the sensor and the report data.
The proxy is required, also when resuming a session; the device filters apply
only when no session is supplied.

```go
session := client.AkamaiBMPIOSSolveSession(
    "4.2.1",
    "com.example.app",
    "1.0.0",
    "http://user:pass@host:port",
).
    WithLanguage("en-US").
    WithIOSVersionRange("18.0", "27.2")

sensor, reportData, err := session.Solve(ctx)
if err != nil {
    return err
}

cookies := session.Cookies()
metadata := session.Metadata()

// Same device and launch timings, fresh sensor.
sensor, reportData, err = session.Solve(ctx)
```

Only the first `Solve` returns the target's cookies and the device metadata
(`Name`, `Model`, `IOSVersion`); the session keeps them for `Cookies` and
`Metadata`. `State` returns the encrypted session state, and `WithSession`
resumes from it on a new session, without the first solve's cookies and
metadata.

### Legacy init/sensor flow

`AkamaiBMPIOSSession` returns a builder and does not make a request. `Create`
makes the initialization request and returns the stateful session. The
initialization request is not charged.

```go
session, err := client.AkamaiBMPIOSSession(
    "4.2.0",
    "com.example.app",
    "1.0.0",
).
    WithIOSVersionRange("17.0.0", "18.9.9").
    WithModel("iPhone14,2").
    Create(ctx)
if err != nil {
    return err
}
```

`StartMillis` is the `starttime` of `/_sec/sdk_challenge.js`.

`Sensor` also only returns a builder. `Generate` makes one charged request and,
on success, automatically advances the session state. Post the challenge
script only when `/_sec/sdk_challenge.js` answered 200 with a body; without it
the sensor reports a challenge that never completed. `WithCPRToken` and
`WithSTS` pass the `/_bm/get_info` token and sts, and `WithCFIString` the CFI
string; each is kept on the session once set.

```go
sensor, reportData, err := session.Sensor().
    WithParamsBytes(paramsResponse).
    WithDCIScriptBytes(dciScript).
    Generate(ctx)
if err != nil {
    return err
}
```

## Akamai Web V3

`AkamaiWebV3Session` returns the session and makes no request; the first
`Sensor` call initializes the remote session and is the first charged request.
The last argument is the browser's `Accept-Language` header value.

```go
session := client.AkamaiWebV3Session(
    userAgent,
    scriptURL,
    scriptBody,
    "en-US,en;q=0.9",
).
    WithIP(proxyIP)

sensor, reportData, err := session.Sensor(ctx, pageURL, abck, bmsz)
if err != nil {
    return err
}
```

The session automatically sends the script on its first request and the latest
opaque encrypted session state on subsequent requests.

## Akamai Web SBSD

`AkamaiWebSBSDSession` returns the session and makes no request; each `Sensor`
call is a charged request. The last argument is the browser's `Accept-Language`
header value.

```go
session := client.AkamaiWebSBSDSession(
    userAgent,
    scriptURL,
    scriptBody,
    "en-US,en;q=0.9",
)

sensor, reportData, err := session.Sensor(ctx, pageURL, bmSo)
if err != nil {
    return err
}
```

The session automatically preserves the encrypted state required for the first
and follow-up SBSD sensor stages.
