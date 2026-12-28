# Sözlerin denetlenmesi ve kanıt

Type: grilling
Status: open
Blocked by: 03, 06

## Question

✓ veya ✗ kararını ne verir ve kanıtı nedir?

- **Bağımsız tanık:** Mock provider'ın aldığı mesajlar bellektedir ve kendisi ölünce silinir. O koşuda tanık kim olur?
- **Eşleştirme:** `deliveries`, `campaign_stats` ve provider'ın listesi kişi kişi nasıl karşılaştırılır?
- **Çift mesaj:** D22'nin izin verdiği tekrar ile hata olan tekrar nasıl ayrılır?
- **Bitiş:** Koşu ne zaman biter, hangi süre aşılırsa ✗ olur? Hiç bitmeyen koşu nasıl kapanır?
- **Kanıtsız koşu:** Arıza hiç etki etmediyse (kampanya önce bittiyse) sonuç ✓ veya ✗ değildir. Üçüncü sonucun adı ne olur?
- **Rastgelelik:** İzin değiştirici kesin sayıyı bozar. Koşuda kapatılır mı, yoksa sözler onu hesaba mı katar?
- Denetimin kendisinin yanlış ✓ vermediği nasıl kanıtlanır?

Önceki kararların yanıtladıkları:

- **Tanık:** Provider kesintide ölmez, kayıtlarını korur. Kanıtsız koşunun adı "denenmedi"dir ("Senaryo listesi ve sözleri").
- **Kanıt** koşu dosyasına yazılır: kişisel veri yok, söz başına en fazla 20 örnek ve toplam sayı ("Koşunun kaydı ve olay akışı").

"Provider arızalarının birleştirilmesi" kararından gelenler:

- Koşu sırasında rastgele hata yoktur; beklenen sonuç yalnızca plandan hesaplanır.
- Provider'ın açılış kimliği değişirse koşu durur, kanıtı kaybolan sözler "denenmedi" olur.
