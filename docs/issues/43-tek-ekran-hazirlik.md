# 43: Hazırlığı tek ekranda toplama

Status: done

**Kaynak:** [DECISIONS.md](../../DECISIONS.md): D8, D48, D49, D50, D52; [ADR 0023](../adr/0023-hazirlik-yerlesimi.md)

## Ne yapılacak

Kitle, Mesajlar ve Kontrol adımları kalkar. Pazarlamacı metni yazıldığı kartta okur, düzeltir ve aynı ekrandan başlatır. Metin yazılırken AI sohbetlerindeki gibi canlı görünür. API değişmez.

## Önce bitmesi gerekenler

- [17: Arayüzü son haline getirme](17-arayuz-son-kontrol.md)

## Kabul kriterleri

- [x] Yazım bitince ekran ve kartlar değişmez; düzeltme ve başlatma aynı ekrandadır
  - `preparation-edit.test.tsx`: "the text stays where it was written and is corrected and launched there", "the email box keeps its place when the writing ends"
- [x] Başlatmaya engel olan neden düğmenin yanındadır ve ilgili karta götürür
  - "the reason for not launching is next to the button and leads to its card"
- [x] Onay penceresi sayıları ve bütün uyarıları gösterir, odak **Vazgeç**'te başlar
  - "the confirmation shows the numbers and every warning", "the dialog starts on cancel and cancelling sends nothing"
- [x] Kapalı adreslerin dökümü ve anahtarı kitle kartında açılır
  - "turning a channel off keeps its text; blocked addresses change the count"
- [x] Bütün akış yalnızca klavyeyle tamamlanır
  - `flow.test.tsx`: "from request to launch and cancel with the keyboard alone"
- [x] Masaüstünde sayfa kaymaz, telefonda yatay taşma olmaz
  - Gözle ve ölçerek: 1366×768 ve 1280×690'da sayfa pencereye eşit; `en-kotu-veri` 320 px'te, `uzun-sms` 390 px'te taşmıyor

## Sınırlar

- Gerçek AI akışı yerel `gemma4:12b` ile denendi (30 Aralık 2026, 1366×768): metin canlı yazıldı, SMS düzenlenirken eski metin soldu, yazım bitince sayfa kaymadı.
- Gerçek telefon, Firefox, Safari ve gerçek ekran okuyucu denenmedi.
- Düzenleme beklenirken eski metnin solması ayrı bir testle sınanmaz.
