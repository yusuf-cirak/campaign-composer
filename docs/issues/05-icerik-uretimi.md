# 05: Metinler ekrana akar

Status: ready-for-agent

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §5, §7; D6, D7, D10, D12, D26, D27, D30, D36

## Ne yapılacak

Kitle hazır olunca SMS ve email metni ekrana akarak yazılır. Email önizlemesi son halindeki gibi görünür. Kurala uymayan metin işaretlenir ve başlatmayı engeller.

## Önce bitmesi gerekenler

- [04: İstekten kitle sayısına](04-istekten-kitleye.md)

## Dikkat

- İçerik çağrısına ham istek değil `brief` gider.
- Structured output büyük parçalarla gelir; akış harf harf olmayabilir.

## Kabul kriterleri

- [ ] Metin üretim bitmeden ekranda görünmeye başlar ve doğrulanana kadar taslak olarak işaretlidir
- [ ] Sekme üretim sırasında kapatılıp açılınca metin tamamlanmış görünür ve ikinci AI çağrısı yapılmaz
- [ ] Bağlantı koparsa ekran kendiliğinden yeniden bağlanır ve eksik metin kalmaz
- [ ] SMS ret metniyle birlikte 160, konu 80 karakterde geçer; bir fazlasında başlatma kapanır
- [ ] Sınır testleri Türkçe karakter ve emoji içerir
- [ ] SMS veya konuda değişken, gövdede bilinmeyen değişken, yanlış indirim yüzdesi ve izinsiz link yakalanır
- [ ] Ret metni AI çıktısından bağımsız olarak her iki kanala eklenir ve önizlemede görünür
- [ ] Metne veya isme yazılan HTML çalışmaz, metin olarak görünür
- [ ] Desteklenmeyen koşul onaylanmadan veya sayı 0 iken içerik çağrısı yapılmaz
- [ ] `api` üretim sırasında yeniden başlarsa kampanya `failed` olur ve elle yeniden denenebilir
