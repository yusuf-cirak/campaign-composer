# 12: Provider hataları ve Retry-After

Status: ready-for-agent

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §6 (Hata sınıfları); D21

## Ne yapılacak

Provider hata verdiğinde yalnızca işe yarayacak tekrarlar yapılır. 429'da kanal, istenen süre kadar durur ve neden ekranda görünür.

## Önce bitmesi gerekenler

- [10: Mesajları limite uyarak gönderme](10-gonderim.md)

## Dikkat

- Retry yalnızca bizim kodumuzdadır; HTTP istemcisi kendi başına tekrar etmez.
- Tabloda D21'in her satırı ayrı bir test olur.

## Kabul kriterleri

- [ ] `Retry-After` iki formatta da uygulanır; süre dolmadan o kanala hiçbir kampanyadan istek gitmez
- [ ] Eksik, bozuk veya geçmiş tarihli `Retry-After` varsayılan beklemeye düşer
- [ ] 429 deneme hakkını azaltmaz
- [ ] Kısmen başarılı batch'te yalnızca hatalı kişiler tekrar denenir
- [ ] Geçersiz adres tekrar denenmez ve `failed` olur
- [ ] Alıcı reddi `skipped` olur ve yalnızca o kanalın iznini kapatır
- [ ] Tamamı 400 alan batch bölünür; bozuk kayıt dışındaki herkese mesaj gider
- [ ] 5 denemeden sonra gönderim `failed` olur
- [ ] 401 kanalı durdurur, kimseyi `failed` yapmaz; düzelince gönderim sürer
- [ ] Art arda hatada kanal durur ve tek batch ile yeniden denenir
