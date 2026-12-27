# Transaction'ı kimin yönettiği

Type: grilling
Status: resolved
Blocked by: 01, 02

## Question

Use case, adımların sırasını transaction'ı bozmadan nasıl yönetir?

- D38'in "tek metotla kaydeder" maddesi kalır mı, yerine ne gelir?
- Yazmanın transaction dışında kalması ve kilit sırasının (D55) unutulması nasıl engellenir?
- Durum değişikliği ile River işinin ve `JobCompleteTx`'in aynı transaction'da kalması nasıl sağlanır?
- Seçilen düzen ek sorgu getirmemelidir.
- Ölçü, üç zor akıştır: hazırlama, tur sonucu, webhook.

## Answer

Kullanıcı 27 Aralık 2026'da yönü onayladı, aynı gün [örnek akışın](07-ornek-akis.md) çalışan kodunu görünce kararı kesinleştirdi.

- **Birçok nesneyi değiştiren `delivery` akışları** transaction provider kullanır: `store.Transact(ctx, func(tx Tx) error)`. Adımların sırası `application/delivery` içindedir, `postgres` yalnızca SQL adımlarını sunar. Bunlar hazırlama, son kontrol, tur sonucu, yarım kalan batch, webhook, kontrol yanıtı, kanal iptali ve bekleyenleri bitirmedir.
- **Tek adımda kaydedilenler** bugünkü gibi tek metotla kalır: `composer`, `campaign`, webhook olayını saklama, temizlik, izin değiştirici. Bu ayrım katmanı değil, yalnızca kayıt biçimini belirler; hepsinin use case'i application'dadır.
- **Veritabanında bir şey değişmez:** aynı transaction, aynı kilitler, aynı sorgular.
- **Neden:** Tur sonucu ve webhook bugün `updateFn` türevidir. Karar döndükten sonra kampanya, sayaç ve River işi de değiştiği için kalan adımlar `postgres`'e yığılmıştır.
- **Bilinen bedel:** ThreeDotsLabs provider'ı yalnızca kenar durumlar için önerir, ilk tercihi `updateFn`'dir. Provider'da kilit sırası application'dan bozulabilir.
- **İzin değiştirici:** `Consent` modeli ve "araya STOP girdiyse geri alma" kuralı `domain`'de tanımlanır, geri alırken kuralı SQL uygular. Rastgele müşteri seçen ve 2 dakika sonra geri alan iş application'dadır. `ConsentChanged` gibi bir olay yayımlanmaz, çünkü dinleyen yoktur (D54).

Yazmanın dışarı kaçması, kilit sırası, zincirin sonu ve loglar [örnek akış](07-ornek-akis.md) ticket'ında karara bağlandı.
