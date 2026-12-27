# Kuralların denetimi

Type: grilling
Status: resolved
Blocked by: 07

## Question

Yeni yapının hangi kurallarını otomatik test korur?

- Uygulamanın yazdığı bir tablonun `domain` modeli yoksa test kalır mı?
- Transaction'ın içindeki kodun dıştaki store'u kullanması testle yakalanır mı, yoksa düz fonksiyon kuralı yeter mi?
- "Her use case kendi dosyasında" ve "SQL dosyası tabloya göre" kuralları testle mi, incelemeyle mi korunur?

## Answer

**Kullanıcının onayını bekliyor.** Kullanıcı 27 Aralık 2026'da bilgisayar başından ayrılırken "planlanmış olan işleri bitir, durmadan devam et" dedi. Aşağıdakiler ajanın önerileridir; soru soru onaylanmadı.

| Kural | Koruma | Neden |
|---|---|---|
| Uygulamanın yazdığı her tablonun modeli vardır | Test | Test, veritabanındaki tabloları okur ve her birini bir `domain` tipine bağlayan listeyle karşılaştırır. Listede olmayan tablo testi düşürür. Yanlış tipe bağlamayı yakalamaz, onu inceleme yakalar |
| Transaction'ın içinden dıştaki store ve provider kullanılmaz | Test | Yazma sessizce transaction'ın dışına kaçar; derleyici görmez. Test, `Transact`'a verilen fonksiyonun içinde metodun alıcısının (`s`, `r`) geçmediğine bakar |
| D55 kilit sırası ve kapanış kontrolü | Çalışma anında ret | [Örnek akışta](07-ornek-akis.md) karara bağlandı |
| Katmanların importları | Var olan test | `test/architecture_test.go` değişmez |
| Her use case kendi dosyasındadır, SQL dosyası tabloya göredir | İnceleme | İhlali hata üretmez. Dosya adını sınayan test, ortak yardımcılar için istisna listesi ister |

- **Bedeli:** İki yeni test, birlikte yaklaşık 60 satır.
