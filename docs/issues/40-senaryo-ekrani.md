# 40: Senaryo ekranı

Status: ready-for-agent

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

- [ ] Hazır senaryo blokları yerleştirir; blok değişince "Kendi senaryom" olur; sözler koşudan önce görünür
- [ ] Birlikte seçilemeyen arıza işaretlenir, nedeni yazar ve koşu başlamaz
- [ ] AI arızası seçilince SMS, Email ve Webhook satırları nedeniyle kapanır
- [ ] Koşu sürerken servislerin durumu, sayılar, olaylar ve süre sözünün ilerlemesi görünür; neyin beklendiği yazar
- [ ] `api` ölüyken ekran canlı kalır ve kampanya sayfasının neden koptuğunu yazar; Postgres ölüyken sayıların saati yazar
- [ ] Bitince bozulan söz en üsttedir; dört sonuç adı ve kanıtıyla görünür
- [ ] Docker yoksa neden ve komut (Windows ile Mac/Linux ayrı) kopyalanabilir; başlamayı engelleyen neden yazar
- [ ] Diğer kampanyaların da etkileneceği yazar
- [ ] Üst menüdeki "Senaryo modu" bağlantısıyla açılır, bütün işlemler klavyeyle yapılır
- [ ] Go testinin ürettiği örnek yanıtlar aynı Zod şemasından geçer; testler jsdom'dadır
- [ ] Masaüstü ve telefon genişliğinde kurulum, süren koşu ve sonuç gözle denenir; genişlik ve tarih buraya yazılır
