# Hata yönetimi

Type: grilling
Status: open
Blocked by: 01

## Question

Hatalar katmanlar arasında nasıl taşınır?

- Beklenen hataların domain'deki tipi ve HTTP koduna çevrildiği tek yer.
- Koşullu `UPDATE` satır değiştirmeyince nedenin (`stale_version`, `generation_in_progress`, `already_launched`) nasıl bulunacağı.
- Provider ve AI hatalarının sınıflandırılması (D21, §5) hangi katmandadır?
- River'a dönen hata ile işin içinde ele alınan hatanın ayrımı.
- Hatanın yalnızca bir kez loglanması, span'e nasıl yazıldığı, dışarıya sızmaması.
- Panic davranışı.
