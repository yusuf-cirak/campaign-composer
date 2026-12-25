# Hız limiti Postgres'teki tek satırdadır

Saniyede 100 mesaj sınırı worker sayısından bağımsız olmalı ve gönderme anında uygulanmalıdır. Kanal başına tek satır ve tek sorgu bunu sağlar.

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D20.

## Elenen seçenekler

- Limiti Redis'te tutmak: aynı algoritma gerekir. Kanal başına saniyede yaklaşık 1 sorgu olduğu için Redis'in hızı fayda sağlamaz. Redis AI akışı için zaten vardır, ama limit ona bağlanırsa Redis kesintisi gönderimi de durdurur; kalıcı kayıt açılmazsa yeniden başlayınca sıra bilgisi silinir.
- Claim anında saymak: worker aldığı mesajları geç gönderirse iki batch aynı saniyeye denk gelir.
- Her işin kendi zamanlayıcısını bellekte tutması: iki iş aynı kanala gönderirse saniyede 200 mesaj çıkar.
- NATS'ın ayarları: [`RateLimit`](https://pkg.go.dev/github.com/nats-io/nats.go/jetstream) saniyedeki biti, [`MaxAckPending`](https://docs.nats.io/learn/jetstream/worker-pool) aynı anda işlenen mesajı sınırlar. İkisi de saniyedeki mesaj sayısı değildir.
- River'ın ayarları: `MaxWorkers` aynı anda çalışan işi sınırlar. Dokümanında saniyelik limit bulunamadı.
- Temporal'ın kuyruk limiti: işin worker'a verildiği anı sınırlar, mesajın gönderildiği anı değil (D39).

## Ölçüm

Postgres 17, 10 eşzamanlı worker, 0-800 ms rastgele gecikme, yaklaşık 33 saniyelik tek çalıştırma.

| Tasarım | Herhangi bir 1 saniyede en fazla |
|---|---|
| Geç kalma kontrolü yok | 200 mesaj |
| Geç kalan sırasını bırakır | 100 mesaj |
