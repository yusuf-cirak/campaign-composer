# 40: Senaryo ekranı

Status: done

**Kaynak:** D67, D46, D52, D53; spec §14; [seçilen taslak](../wayfinder/senaryo/issues/10-senaryo-ekrani.md); [ADR 0036](../adr/0036-senaryo-modu.md)

## Ne yapılacak

`/scenario` sayfasında arızalar zaman çizgisine konur, koşu canlı izlenir, sonuç kanıtıyla okunur.

## Önce bitmesi gerekenler

- [36](36-provider-arizalari-kosulari.md)
- [37](37-surec-olumleri.md)
- [38](38-ai-arizalari.md)

## Dikkat

- Taslak `prototype/scenario-screen` dalındadır, kodu kopyalanmaz. "En fazla 8 dk" metni yanıltıcıdır: sınır son arızadan sayılır.
- Yeniden bağlanma mantığı D52'dekiyle ortaktır, ikinci kopyası yazılmaz.
- Sonuç yalnızca renkle anlatılmaz, adı da yazar.

## Kabul kriterleri

- [x] Hazır senaryo blokları yerleştirir; blok değişince "Kendi senaryom" olur; sözler koşudan önce görünür
- [x] Birlikte seçilemeyen arıza işaretlenir, nedeni yazar ve koşu başlamaz
- [x] AI arızası seçilince SMS, Email ve Webhook satırları nedeniyle kapanır
- [x] Koşu sürerken servislerin durumu, sayılar, olaylar ve süre sözünün ilerlemesi görünür; neyin beklendiği yazar
- [x] `api` ölüyken ekran canlı kalır ve kampanya sayfasının neden koptuğunu yazar; Postgres ölüyken sayıların saati yazar
- [x] Bitince bozulan söz en üsttedir; dört sonuç adı ve kanıtıyla görünür
- [x] Docker yoksa neden ve komut (Windows ile Mac/Linux ayrı) kopyalanabilir; başlamayı engelleyen neden yazar
- [x] Diğer kampanyaların da etkileneceği yazar
- [x] Üst menüdeki "Senaryo modu" bağlantısıyla açılır, bütün işlemler klavyeyle yapılır
- [x] Go testinin ürettiği örnek yanıtlar aynı Zod şemasından geçer; testler jsdom'dadır
- [x] Masaüstü ve telefon genişliğinde kurulum, süren koşu ve sonuç gözle denenir; genişlik ve tarih buraya yazılır

## Sonuç

- Kurulum, süren koşu ve sonuç aynı zaman çizgisidir (`web/src/components/scenario/`). Koşu `?run=` ile adreste durur, yenilenince kaybolmaz.
- Canlı akış `web/src/live/use-live-state.ts` içindedir; kampanya ve koşu aynı kodu kullanır.
- Çakışma kuralları ve sözlerin listesi ekranda da hesaplanır. Go testi (`TestContract_ResponseExamples`) `conflicts.json` ve `promised.json` dosyalarını üretir, ekranın testi aynı sonucu verdiğini denetler. Biri değişirse testler düşer.
- Süre sözleri (gönderimin sürmesi, AI hatasının görünmesi) koşarken sınırıyla ilerler; diğerleri koşu sonunda denetlenir.
- Gözle deneme, 29 Aralık 2026: 1280, 390 ve 320 piksel. Kurulum, Docker yokken, engel varken, 20 arızayla, süren koşu, AI koşusu ve sonuç. Hiçbirinde sayfa yana kaymaz; telefonda zaman çizgisi kendi içinde kayar.
