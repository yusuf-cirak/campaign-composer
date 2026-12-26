# 05: Metinler ekrana akar

Status: ready-for-agent

**Kaynak:** [spec](../spec.md) ve [DECISIONS.md](../../DECISIONS.md): spec §5, §7; D6, D7, D10, D12, D26, D27, D30, D36, D48, D50, D52, D54

## Ne yapılacak

Kitle hazır olunca SMS ve email metni ekrana akarak yazılır. Email önizlemesi son halindeki gibi görünür. Kurala uymayan metin işaretlenir ve başlatmayı engeller.

## Önce bitmesi gerekenler

- [04: İstekten kitle sayısına](04-istekten-kitleye.md)

## Dikkat

- İçerik çağrısına ham istek değil `brief` gider.
- Structured output büyük parçalarla gelir; akış harf harf olmayabilir. Ekran gelen parçayı küçük adımlarla döker (D50).

## Kabul kriterleri

- [ ] Metin üretim bitmeden ekranda görünmeye başlar ve doğrulanana kadar taslak olarak işaretlidir
- [ ] İlk üretimde kitle, SMS ve email aynı ekranda sırayla dolar; yazılan son karakter masaüstünde ve telefonda görünür kalır
- [ ] Sekme üretim sırasında kapatılıp açılınca metin tamamlanmış görünür ve ikinci AI çağrısı yapılmaz
- [ ] Bağlantı koparsa ekran son aldığı parçadan devam eder; metin eksik veya çift olmaz
- [ ] Sayfa üretim sırasında yenilenince metnin başı da görünür
- [ ] `worker` AI yazarken ölünce yarım metin silinir, "Yazım yarıda kaldı, baştan yazılıyor" yazar ve yeni metin akar; ekran o sırada kopuksa dönünce süren yazımı veya son hali gösterir
- [ ] Yeniden bağlanırken 502 gelirse ekran denemeyi sürdürür; hiçbir deneme AI'ı çağırmaz
- [ ] Yanıt Valkey'de tamamlanmış ama Postgres'e yazılmadan `worker` ölmüşse sonuç Valkey'den kurtarılır, AI çağrılmaz
- [ ] Valkey üretim sırasında kapatılınca üretim tamamlanır ve sonuç ekranda görünür
- [ ] SMS ret metniyle birlikte 160, konu 80 karakterde geçer; bir fazlasında başlatma kapanır
- [ ] Sınır testleri Türkçe karakter ve emoji içerir
- [ ] SMS veya konuda değişken, gövdede bilinmeyen değişken, `{%`, yanlış indirim yüzdesi ve izinsiz link yakalanır
- [ ] Kurala uymayan metin saklanır ve kartta nedeniyle görünür; istenenden farklı indirim yalnızca uyarıdır, başlatmayı kapatmaz
- [ ] Ret metni AI çıktısından bağımsız olarak her iki kanala eklenir ve önizlemede görünür
- [ ] Metne veya isme yazılan HTML çalışmaz, metin olarak görünür
- [ ] Desteklenmeyen koşul onaylanmadan veya sayı 0 iken içerik çağrısı yapılmaz
- [ ] Üretim sırasında çıkıp geri gelen pazarlamacı hazır sonucu görür
- [ ] İçerik üretimi başarısız olunca kampanya `ready` kalır, kitle kartı çalışır ve hata yalnızca metin kartlarında görünür
- [ ] 0 kişilik kanal için metin üretilmez
- [ ] Başarısız üretimde Tekrar dene butonuna 20 eşzamanlı basış tek iş açar
- [ ] `invalid_output` sonrası **Tekrar dene** AI'ı gerçekten çağırır; Valkey'de duran eski yanıt kullanılmaz
- [ ] İkinci deneme de başarısız olduktan sonra gelen gecikmiş ilk **Tekrar dene** 409 alır ve AI çağrılmaz
- [ ] Başka bir üretimden kalan `Last-Event-ID` ile bağlanan ekran taslağın tamamını alır
- [ ] Üretimin bittiğini söyleyen `state` olayından sonra o üretimin taslağı gelmez
