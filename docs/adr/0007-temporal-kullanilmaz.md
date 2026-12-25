# Temporal kullanılmaz

Temporal çökme sonrası devamı ve adım geçmişini hazır verir. Gönderim akışı kısa olduğu ve zor kısımları yine bizde kaldığı için ek sunucusuna değmez.

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D39.

## Neden seçilmedi

- [Hız limiti](https://docs.temporal.io/develop/worker-tuning-reference) mesajı değil, başlatılan görevi sayar.
- Worker gönderip bildirmeden çökerse [görev tekrar çalışır](https://docs.temporal.io/activity-definition). `message_id` ve sorgu yine gerekir.
- Tamamlanan adımın sonucu saklanır. İzin kontrolü ayrı adım olursa, gönderme tekrarlanırken eski "evet" geçerli kalır ve izinsiz mesaj gider. Kontrol ile gönderme aynı adımda olmalıdır; River'da da aynısı yapılır.
- İşi kampanya durumuyla aynı transaction'da başlatma, izin kontrolü, tekillik ve sayaçlar yine bizde kalır.

## Bedeli olurdu

Ek sunucu ve veritabanları, [workflow başına 51.200 olay sınırı](https://docs.temporal.io/self-hosted-guide/defaults), workflow kodunda sürümleme ve ikinci bir retry katmanı.

## Yeniden değerlendirilir

Zamanlanmış gönderim, durdurup sürdürme veya çok adımlı müşteri akışları kapsama girerse. Karar dokümana dayanır, deneme yapılmadı.
