(function () {
  'use strict';

  function parsePemCert(pemText) {
    try {
      var b64 = pemText.replace(/-----BEGIN CERTIFICATE-----/, '')
                       .replace(/-----END CERTIFICATE-----/, '')
                       .replace(/\s+/g, '');
      var binary = atob(b64);
      var bytes = new Uint8Array(binary.length);

      for (var i = 0; i < binary.length; i++) bytes[i] = binary.charCodeAt(i);

      function readASN1(data, offset) {
        var tag = data[offset++];
        var len = data[offset++];

        if (len & 0x80) {
          var numBytes = len & 0x7f;
          len = 0;
          for (var i = 0; i < numBytes; i++) len = (len << 8) | data[offset++];
        }

        return { tag: tag, offset: offset, length: len };
      }

      function readTime(data, offset, length, tag) {
        var s = '';
        for (var i = 0; i < length; i++) s += String.fromCharCode(data[offset + i]);

        if (tag === 0x17) {
          var y = parseInt(s.slice(0, 2));
          y += (y >= 50) ? 1900 : 2000;

          return new Date(Date.UTC(y, parseInt(s.slice(2, 4))-1, parseInt(s.slice(4, 6)), parseInt(s.slice(6, 8)), parseInt(s.slice(8, 10)), parseInt(s.slice(10, 12))));
        }

        return new Date(Date.UTC(parseInt(s.slice(0, 4)), parseInt(s.slice(4, 6))-1, parseInt(s.slice(6, 8)), parseInt(s.slice(8, 10)), parseInt(s.slice(10, 12)), parseInt(s.slice(12, 14))));
      }

      function readString(data, offset, length) {
        var s = '';
        for (var i = 0; i < length; i++) s += String.fromCharCode(data[offset + i]);

        return s;
      }

      function toHex(data, offset, length) {
        var h = '';

        for (var i = 0; i < length; i++) {
          if (i > 0) h += ':';
          h += ('0' + data[offset + i].toString(16)).slice(-2).toUpperCase();
        }

        return h;
      }

      function extractDN(data, offset, end) {
        var parts = [];

        var oidNames = {
          '550406': 'C', '550408': 'ST', '550407': 'L',
          '55040a': 'O', '55040b': 'OU', '550403': 'CN'
        };

        var pos = offset;

        while (pos < end) {
          var set = readASN1(data, pos);

          if (set.tag !== 0x31) { pos = set.offset + set.length; continue; }
          var seq = readASN1(data, set.offset);

          if (seq.tag !== 0x30) { pos = set.offset + set.length; continue; }
          var oid = readASN1(data, seq.offset);

          if (oid.tag === 0x06) {
            var oidHex = '';

            for (var i = 0; i < oid.length; i++) oidHex += ('0' + data[oid.offset + i].toString(16)).slice(-2);

            var val = readASN1(data, oid.offset + oid.length);
            var value = readString(data, val.offset, val.length);
            var name = oidNames[oidHex] || oidHex;

            parts.push(name + '=' + value);
          }

          pos = set.offset + set.length;
        }

        return parts;
      }

      function extractCN(dnParts) {
        for (var i = 0; i < dnParts.length; i++) {
          if (dnParts[i].startsWith('CN=')) return dnParts[i].substring(3);
        }

        return '';
      }

      function identifySigAlgo(data, offset) {
        var oid = readASN1(data, offset);

        if (oid.tag !== 0x06) return '未知';

        var oidHex = '';

        for (var i = 0; i < oid.length; i++) oidHex += ('0' + data[oid.offset + i].toString(16)).slice(-2);

        var algoMap = {
          '2a864886f70d01010b': 'SHA256withRSA',
          '2a864886f70d010105': 'SHA1withRSA',
          '2a864886f70d01010c': 'SHA384withRSA',
          '2a864886f70d01010d': 'SHA512withRSA',
          '2a8648ce3d040302': 'ECDSA-SHA256',
          '2a8648ce3d040303': 'ECDSA-SHA384',
        };

        return algoMap[oidHex] || 'OID:' + oidHex;
      }

      function extractPublicKeyInfo(data, offset) {
        var spki = readASN1(data, offset);
        var algoSeq = readASN1(data, spki.offset);
        var algoOid = readASN1(data, algoSeq.offset);
        var oidHex = '';

        for (var i = 0; i < algoOid.length; i++) oidHex += ('0' + data[algoOid.offset + i].toString(16)).slice(-2);

        var keyBits = readASN1(data, algoSeq.offset + algoSeq.length);
        var keyBitLen = keyBits.length * 8;

        if (oidHex === '2a864886f70d010101') {

          return 'RSA ' + (keyBitLen - 16) + ' bits';
        } else if (oidHex === '2a8648ce3d0201') {
          var paramOid = readASN1(data, algoOid.offset + algoOid.length);
          var paramHex = '';
          for (var i = 0; i < paramOid.length; i++) paramHex += ('0' + data[paramOid.offset + i].toString(16)).slice(-2);
          var curves = { '2a8648ce3d030107': 'P-256', '2b81040022': 'P-384', '2b81040023': 'P-521' };

          return 'ECDSA ' + (curves[paramHex] || paramHex);
        }

        return '未知';
      }

      function extractSAN(data, offset, end) {
        var sans = [];
        var pos = offset;

        while (pos < end) {
          var item = readASN1(data, pos);
          var tagNum = item.tag & 0x1f;

          if (tagNum === 2) {
            sans.push({ type: 'DNS', value: readString(data, item.offset, item.length) });
          } else if (tagNum === 1) {
            sans.push({ type: 'email', value: readString(data, item.offset, item.length) });
          } else if (tagNum === 6) {
            sans.push({ type: 'URI', value: readString(data, item.offset, item.length) });
          } else if (tagNum === 7) {
            if (item.length === 4) {
              sans.push({ type: 'IP', value: data[item.offset] + '.' + data[item.offset+1] + '.' + data[item.offset+2] + '.' + data[item.offset+3] });
            } else if (item.length === 16) {
              sans.push({ type: 'IP', value: 'IPv6(' + item.length + 'B)' });
            } else {
              sans.push({ type: 'IP', value: '(' + item.length + 'B)' });
            }
          }

          pos = item.offset + item.length;
        }

        return sans;
      }

      function findExtensions(data, tbsOffset, tbsEnd) {
        var pos = tbsOffset;

        for (var skip = 0; skip < 6; skip++) {
          var el = readASN1(data, pos);
          if (el.tag === 0xa0 && skip === 0) { pos = el.offset + el.length; continue; }
          pos = el.offset + el.length;
        }

        while (pos < tbsEnd) {
          var el = readASN1(data, pos);

          if (el.tag === 0xa3) {
            return { offset: el.offset, end: el.offset + el.length };
          }

          pos = el.offset + el.length;
        }

        return null;
      }

      var EKU_OIDS = {
        '2b06010505070301': 'serverAuth',
        '2b06010505070302': 'clientAuth',
        '2b06010505070303': 'emailProtection',
        '2b06010505070304': 'codeSigning',
        '2b06010505070308': 'timeStamping',
        '2b06010505070309': 'OCSPSigning',
        '551d2500': 'anyExtendedKeyUsage'
      };

      function parseExtensions(data, extOffset, extEnd) {
        var extsSeq = readASN1(data, extOffset);
        var pos = extsSeq.offset;
        var end = extsSeq.offset + extsSeq.length;
        var san = [];
        var eku = [];

        while (pos < end) {
          var extSeq = readASN1(data, pos);

          if (extSeq.tag === 0x30) {
            var oid = readASN1(data, extSeq.offset);

            if (oid.tag === 0x06) {
              var oidHex = '';
              for (var i = 0; i < oid.length; i++) oidHex += ('0' + data[oid.offset + i].toString(16)).slice(-2);

              if (oidHex === '551d11') {
                var next = readASN1(data, oid.offset + oid.length);
                var octet = next;

                if (next.tag === 0x01) { octet = readASN1(data, next.offset + next.length); }

                if (octet.tag === 0x04) {
                  var sanSeq = readASN1(data, octet.offset);

                  san = extractSAN(data, sanSeq.offset, sanSeq.offset + sanSeq.length);
                }
              } else if (oidHex === '551d25') {
                var nextEku = readASN1(data, oid.offset + oid.length);
                var octetEku = nextEku;

                if (nextEku.tag === 0x01) { octetEku = readASN1(data, nextEku.offset + nextEku.length); }

                if (octetEku.tag === 0x04) {
                  var ekuSeq = readASN1(data, octetEku.offset);
                  var ekuPos = ekuSeq.offset;
                  var ekuEnd = ekuSeq.offset + ekuSeq.length;

                  while (ekuPos < ekuEnd) {
                    var ekuOid = readASN1(data, ekuPos);

                    if (ekuOid.tag === 0x06) {
                      var ekuHex = '';
                      for (var j = 0; j < ekuOid.length; j++) ekuHex += ('0' + data[ekuOid.offset + j].toString(16)).slice(-2);
                      eku.push(EKU_OIDS[ekuHex] || ekuHex);
                    }
                    ekuPos = ekuOid.offset + ekuOid.length;
                  }
                }
              }
            }
          }

          pos = extSeq.offset + extSeq.length;
        }

        return { san: san, eku: eku };
      }

      // Certificate -> SEQUENCE
      var cert = readASN1(bytes, 0);
      // TBSCertificate -> SEQUENCE
      var tbs = readASN1(bytes, cert.offset);
      var tbsEnd = tbs.offset + tbs.length;
      var pos = tbs.offset;

      // version [0] EXPLICIT
      var v = readASN1(bytes, pos);
      if (v.tag === 0xa0) { pos = v.offset + v.length; }
      // serialNumber
      var serial = readASN1(bytes, pos);
      var serialHex = toHex(bytes, serial.offset, Math.min(serial.length, 20));
      pos = serial.offset + serial.length;
      // signature algorithm
      var sigAlgoNode = readASN1(bytes, pos);
      var sigAlgoStr = identifySigAlgo(bytes, sigAlgoNode.offset);
      pos = sigAlgoNode.offset + sigAlgoNode.length;
      // issuer
      var issuerNode = readASN1(bytes, pos);
      var issuerParts = extractDN(bytes, issuerNode.offset, issuerNode.offset + issuerNode.length);
      var issuerCN = extractCN(issuerParts);
      pos = issuerNode.offset + issuerNode.length;
      // validity
      var validityNode = readASN1(bytes, pos);
      var vPos = validityNode.offset;
      var notBeforeNode = readASN1(bytes, vPos);
      var notBefore = readTime(bytes, notBeforeNode.offset, notBeforeNode.length, notBeforeNode.tag);
      var notAfterNode = readASN1(bytes, notBeforeNode.offset + notBeforeNode.length);
      var notAfter = readTime(bytes, notAfterNode.offset, notAfterNode.length, notAfterNode.tag);
      pos = validityNode.offset + validityNode.length;
      // subject
      var subjectNode = readASN1(bytes, pos);
      var subjectParts = extractDN(bytes, subjectNode.offset, subjectNode.offset + subjectNode.length);
      var subjectCN = extractCN(subjectParts);
      pos = subjectNode.offset + subjectNode.length;
      // subjectPublicKeyInfo
      var pubKeyInfo = extractPublicKeyInfo(bytes, pos);
      // extensions -> SAN + extKeyUsage
      var extBlock = findExtensions(bytes, tbs.offset, tbsEnd);
      var extInfo = extBlock ? parseExtensions(bytes, extBlock.offset, extBlock.end) : { san: [], eku: [] };

      var isCA = issuerParts.join(',') === subjectParts.join(',') && issuerParts.length > 0;

      var spiffeIds = extInfo.san
        .filter(function (s) { return s.type === 'URI' && s.value.indexOf('spiffe://') === 0; })
        .map(function (s) { return s.value; });

      // 与后端 pkg/tlsutil.classifyRole 一致: 无 EKU 时按 SAN 兜底。
      // 本页 Makefile 签的单向 TLS 证书常常没有 serverAuth, 否则会被当成 unknown,
      // 存储 key 变成 CN, 回显却是 server::SAN, 再上传会拆成两张卡且私钥对不上。
      var role = 'unknown';
      if (isCA) {
        role = 'ca';
      } else if (extInfo.eku.indexOf('clientAuth') !== -1) {
        role = 'client';
      } else if (extInfo.eku.indexOf('serverAuth') !== -1) {
        role = 'server';
      } else if (spiffeIds.length) {
        role = 'client';
      } else if (extInfo.san.some(function (s) { return s.type === 'DNS' || s.type === 'IP'; })) {
        role = 'server';
      }

      return {
        subject: subjectCN,
        subjectFull: subjectParts.join(', '),
        issuer: issuerCN,
        issuerFull: issuerParts.join(', '),
        notBefore: notBefore,
        notAfter: notAfter,
        serial: serialHex,
        sigAlgo: sigAlgoStr,
        publicKey: pubKeyInfo,
        san: extInfo.san,
        eku: extInfo.eku,
        isCA: isCA,
        role: role,
        spiffeIds: spiffeIds,
        isWildcard: subjectCN.startsWith('*.')
      };
    } catch (e) {

      return null;
    }
  }

  window.parsePemCert = parsePemCert;
})();
