- The dhcpd host overlay now sends option 60 (`vendor-class-identifier`)
  `HTTPClient` back to HTTP boot clients, as dnsmasq already did. UEFI firmware
  uses it to recognize an offer as an HTTP boot offer. #2231
