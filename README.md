# Draft #

Socks5

## Negotiation ##

Bad response
```bash
printf '\x05\x01\x00' | nc 127.0.0.1 8080 | xxd
# =>
# 0x05 socker version
# 0xff no acceptable methods
# 00000000: 05ff
```

Good response
```bash
printf '\x05\x01\x00' | nc 127.0.0.1 8080 | xxd
# =>
# 0x05 socker version
# 0x00 socks proxy with no auth method
# 00000000: 0500
```

## Connect request ##

All requests and responses are described in the spec: https://datatracker.ietf.org/doc/html/rfc1928

Once negotiation is done, the client sends a subsequent connect request:

```
+------+----+-----+-----+------+----------+----------+
|      |VER | CMD | RSV | ATYP | DST.ADDR | DST.PORT |
+------+----+-----+-----+------+----------+----------+
| size | 1  |  1  | 1   |  1   | Variable | 2        |
+------+----+-----+-----+------+----------+----------+
```

* First 4 bytes: version, cmd, reserved, atyp. VER should be 5, RSV should be 0.
* Parse CMD: 0x01 CONNECT, 0x02 BIND, 0x03 UDP ASSOCIATE (reject with a SOCKS error reply for now)
* ATYP gives the DST.ADDR type: 0x01 - 4-byte IPv4, 0x03 - 1-byte length + domain name, 0x04 - 16-byte IPv6
* DST.ADDR - self explanatory
* DST.POR - 2-byte port (big-endian)

Successful reply to the connect request should look like this:
```
05   00  00   01     00 00 00 00  00 00
^ver ^ok ^rsv ^atyp  ^bind addr   ^port
```

Bind address can be zeros for CONNECT; clients usually ignore it.

Test:
curl --socks5-hostname 127.0.0.1:8080 https://example.com

## Full picture for one client connection ##

On a single TCP connection, the client sends messages one after another:

1. Greeting:     [VER][NMETHODS][METHODS...]
2. Reply:        [VER][METHOD]
3. Request:      [VER][CMD][RSV][ATYP][ADDR...][PORT]
4. Reply:        [VER][REP][RSV][ATYP][BIND...][PORT]
5. Then:         raw HTTP/TLS bytes (the actual website traffic)