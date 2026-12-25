# Arka plan işleri River'dadır, NATS kullanılmaz

Kampanya durumu ile iş birlikte kaydedilmelidir. River bunu uygulamanın kendi Postgres'inde yapar; NATS aynı güvence için outbox isterdi.

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D15, D16.

## Elenen seçenekler

- Kendi outbox'ımız: River'ın hazır verdiğini yeniden yazmak olurdu.
- asynq: Redis uyumlu ayrı bir servis ister ve iş, kampanya durumuyla aynı transaction'da yazılamaz.
- NATS'ta kanal başına kuyruk: tekrar teslim ve gecikmeli deneme hazır gelirdi. Ama mesaj sayısına göre hız limiti bulunamadı (D20), izin ve tekillik için Postgres'e yine gidilirdi ve iki kuyruğu eşit tutmak ek iş olurdu.
- `deliveries` tablosunu kaldırıp kişi kaydını River işinde tutmak: mümkündür, çünkü biten işlerin [saklama süresi ayarlanabilir](https://riverqueue.com/docs/maintenance-services). Ama her kişi yine ayrı iş olur ve toplu gönderim ile eşit pay kaybedilir.
- Kendi kuyruğumuzu `deliveries` üzerinde yazmak: sahiplenme, süre takibi ve çökeni kurtarma kodunu biz yazardık. Bunları River hazır verir.

## NATS neden çıkarıldı

- Yalnızca üç haber taşıyordu: kampanya başladı, durum değişti, sayılar değişti. Kişiler zaten `deliveries` tablosundaydı.
- Postgres'e yazıp sonra NATS'a yollamak arada çökmeye açıktır. Bunu önlemek için outbox yine gerekirdi.
- Olayları tek bir uygulama dinliyor. Bir servis, iletici kodu ve "NATS kapalı" senaryosu karşılığında kazanç yoktu.

## Neden her kişi ayrı bir River işi değil

5.000 mesaj 5.000 iş yerine yaklaşık 50 iş olur. Limit 100 mesajda bir sorguyla korunur ve provider'ın toplu gönderimi kullanılır.

## Yeniden değerlendirilir

Olayları başka bağımsız servisler de dinlemeye başlarsa veya hacim Postgres'i zorlarsa.
