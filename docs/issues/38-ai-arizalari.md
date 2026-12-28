# 38: AI arızaları

Status: ready-for-agent

**Kaynak:** D63, D65; spec §14; [ADR 0036](../adr/0036-senaryo-modu.md)

## Ne yapılacak

Sahte AI hata verir, susar, bozuk yanıt döner; `worker` metnin yarısında ölür. Koşu mesaj göndermez.

## Önce bitmesi gerekenler

- [34](34-kosu-yoneticisi.md)
- [35](35-sozlerin-denetimi.md)
- [37](37-surec-olumleri.md)

## Dikkat

- `llm.Mock` kullanılmaz, istek gerçek istemciden (`llm.Live`) geçer.
- Ekranda gerçekte ücret ödenmediği yazar.
- 3 dakikalık sınır hesaptır (2,6 dakika), burada ölçülür.

## Kabul kriterleri

- [ ] Hata: iki 529 sonrası hata görünür, **Tekrar dene** ile tamamlanır
- [ ] Yanıt vermeme: 105 saniyede hata görünür, çağrı kendiliğinden tekrarlanmaz
- [ ] Bozuk yanıt: tek düzeltme çağrısıyla düzelir
- [ ] Yazarken `worker` ölümü: üretim en geç 3 dakikada yeniden başlar, metin için en fazla 2 ücretli çağrı olur; ölçülen süre buraya yazılır
- [ ] "Gereksiz ücretli çağrı yapılmaz" sahte AI'ın kaydıyla denetlenir; kayıt eksikse "denenmedi" olur
- [ ] AI arızası gönderim arızasıyla birlikte seçilemez, süreç ölümleriyle seçilebilir
- [ ] **Tekrar dene**'yi `runner` normal API ile yapar ve olaylara yazar
