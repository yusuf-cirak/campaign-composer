# Beklenen hata tipli, bilinmeyen toplu hata kanalı durdurur

Hatanın katmanlar arasında nasıl taşındığı, nerede loglandığı ve bütün batch'i vuran hatada ne yapılacağı.

Geçerli karar: [DECISIONS.md](../../DECISIONS.md), D58, D21 ve D44.

## Elenen seçenekler

- **Kişiyi göstermeyen her 400'de kanalı iptal etmek (önceki karar):** Aradaki bir proxy HTML gövdeli 400 dönse 5.000 kişilik kampanya geri alınamaz biçimde iptal olurdu. İptal yalnızca nedeni bilinen hatada yapılır.
- **Tanınmayan toplu hatada göndermeyi sürdürmek:** Binlerce kişi aynı hatayla `failed` olurdu.
- **Tanınmayan yanıtı "gitmedi" saymak:** Provider mesajı almışsa kişi iki mesaj alırdı. Belirsiz sayılıp sorulur.
- **HTTP kodunu `domain`'de taşımak:** Aynı hata River işinde de kullanılır; `domain` yalnızca türünü bilir.
- **Satır değişmeyince yazmayı tekrarlamak:** Pazarlamacının görmediği bir durumun üzerine yazılabilirdi.
- **Neden için ayrı SQL sorgusu:** Kural hem Go'da hem SQL'de yazılmış olurdu. Aynı `domain` kontrolü yeniden çalışır.
- **`JobSnooze` ve `JobCancel`:** Bekleme ve iptal zaten kendi tablolarımızdadır; ikinci kaynak zinciri koparabilir.
- **Hata metninden telefon ve email ayıklayan filtre:** Kaçırdığı biçimi kimse fark etmez. Metin kaynağında hiç alınmaz.
- **Bütün goroutine'lerde panic yakalamak:** Süreç bozuk durumla çalışmaya devam ederdi.

## Ölçüm

27 Aralık 2026, Go 1.27.4, Fiber v3.8.0.

| Deneme | Sonuç |
|---|---|
| `json/v2`, bilinmeyen alan adı `ayse@example.com` | Hata metni adresi aynen içeriyor |
| `json/v2`, sığmayan sayı | Hata metni sayıyı aynen içeriyor |
| Fiber'ın varsayılan hata işleyicisi | İç hata metnini istemciye yolluyor |

**Kaynaktan okundu, denenmedi:** `otelriver` v0.12.0 işin hata metnini span durumuna yazar. River v0.51.3 iş panic'ini, Fiber'ın SSE eklentisi akış içindeki panic'i yakalar. Bizim başlattığımız goroutine'i kimse yakalamaz.

## Bilinen sınır

Kanalın durması bütün kampanyaları bekletir, çünkü bekleme kanal başınadır. Tek kampanyaya özgü bir tanınmayan hata, diğerlerini de o sürece dakikada bir tura düşürür. Pazarlamacı o kanalı iptal ederek bunu bitirebilir; en geç 24 saatte bekleyenlerin süresi dolar.
