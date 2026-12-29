# 38: AI arızaları

Status: done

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

- [x] Hata: iki 529 sonrası hata görünür, **Tekrar dene** ile tamamlanır
- [x] Yanıt vermeme: 105 saniyede hata görünür, çağrı kendiliğinden tekrarlanmaz
- [x] Bozuk yanıt: tek düzeltme çağrısıyla düzelir
- [x] Yazarken `worker` ölümü: üretim en geç 3 dakikada yeniden başlar, metin için en fazla 2 ücretli çağrı olur; ölçülen süre buraya yazılır
- [x] "Gereksiz ücretli çağrı yapılmaz" sahte AI'ın kaydıyla denetlenir; kayıt eksikse "denenmedi" olur
- [x] AI arızası gönderim arızasıyla birlikte seçilemez, süreç ölümleriyle seçilebilir
- [x] **Tekrar dene**'yi `runner` normal API ile yapar ve olaylara yazar

## Sonuç (29 Aralık 2026)

| Gerçek koşu | Süre | Ücretli sayılan çağrı | Ölçüm |
|---|---|---|---|
| AI hatası | 5 sn | 2 | Hata ilk 529'dan 2,1 saniye sonra göründü |
| AI bozuk yanıt | 5 sn | 3 | Tek düzeltme çağrısı |
| AI yanıt vermiyor | 115 sn | 3 | Hata 105,3 saniyede göründü |
| AI yazarken `worker` ölümü | 151 sn | 3 (metin için 2) | Üretim ölümden 89,3 saniye sonra yeniden başladı |

Hepsinde bütün sözler ✓. 105 saniyelik sınıra, hatanın kaydedilip okunması için 5 saniye pay eklenir.

- İlk üçünü `TestScenario_FaultsOfTheAI` gerçek istemciyle, dördüncüsünü gerçek koşu kanıtlar.
- `TestJudge_PaidCalls`: 529 ücretsizdir, ikinci doğru yanıt ✗, eksik kayıt "denenmedi" olur.
- AI arızasının başlangıcı ve süresi seçilmez; çağrı gelince verilir. AI koşusunda süreç ölümünün gönderim sözleri aranmaz.
