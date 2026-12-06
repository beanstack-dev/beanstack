package server

import (
	agentdns "beanstack/api/agent/dns"
	"beanstack/internal/shared/logging"
	"context"
	"net"
	"strings"

	"github.com/miekg/dns"
	"go.uber.org/zap"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
)

const answerTTL = 30

func (s *Server) buildReply(ctx context.Context, raw []byte, interfaceIndex uint32) []byte {
	logger := logging.FromContext(ctx)

	query := new(dns.Msg)

	err := query.Unpack(raw)
	if err != nil {
		logger.Debugf("dropping unparsable query on interface %d: %v", interfaceIndex, err)
		return nil
	}

	if query.Response {
		return nil
	}

	reply := new(dns.Msg)
	reply.SetReply(query)
	reply.Authoritative = true
	reply.RecursionAvailable = false

	if query.Opcode != dns.OpcodeQuery || len(query.Question) != 1 {
		reply.Rcode = dns.RcodeRefused
		return s.pack(logger, query, reply)
	}

	question := query.Question[0]
	if question.Qclass != dns.ClassINET {
		reply.Rcode = dns.RcodeRefused
		return s.pack(logger, query, reply)
	}

	instanceName, networkName, ok := parseQuestionName(question.Name)
	if !ok {
		reply.Rcode = dns.RcodeRefused
		return s.pack(logger, query, reply)
	}

	resolved, err := s.agent.ResolveName(ctx, &agentdns.ResolveNameRequest{
		InterfaceIndex: interfaceIndex,
		InstanceName:   instanceName,
		NetworkName:    networkName,
	})
	if err != nil {
		if status.Code(err) == codes.NotFound {
			reply.Rcode = dns.RcodeNameError
			return s.pack(logger, query, reply)
		}

		logger.Errorf("resolving %q on interface %d: %v", question.Name, interfaceIndex, err)

		reply.Rcode = dns.RcodeServerFailure

		return s.pack(logger, query, reply)
	}

	for _, address := range resolved.GetAddresses() {
		ip := net.ParseIP(address.GetAddress())
		if ip == nil {
			logger.Errorf("agent returned an unparsable address %q for %q", address.GetAddress(), question.Name)

			reply.Rcode = dns.RcodeServerFailure
			reply.Answer = nil

			return s.pack(logger, query, reply)
		}

		header := dns.RR_Header{
			Name:  question.Name,
			Class: dns.ClassINET,
			Ttl:   answerTTL,
		}

		if v4 := ip.To4(); v4 != nil {
			if question.Qtype == dns.TypeA {
				header.Rrtype = dns.TypeA
				reply.Answer = append(reply.Answer, &dns.A{Hdr: header, A: v4})
			}
		} else {
			if question.Qtype == dns.TypeAAAA {
				header.Rrtype = dns.TypeAAAA
				reply.Answer = append(reply.Answer, &dns.AAAA{Hdr: header, AAAA: ip})
			}
		}
	}

	return s.pack(logger, query, reply)
}

func parseQuestionName(name string) (string, string, bool) {
	trimmed := strings.TrimSuffix(strings.ToLower(name), ".")
	labels := strings.Split(trimmed, ".")

	switch {
	case len(labels) == 1 && labels[0] != "":
		return labels[0], "", true

	case len(labels) == 2 && labels[1] == "internal":
		return labels[0], "", true

	case len(labels) == 3 && labels[2] == "internal":
		return labels[0], labels[1], true

	default:
		return "", "", false
	}
}

func (s *Server) pack(logger *zap.SugaredLogger, query *dns.Msg, reply *dns.Msg) []byte {
	size := dns.MinMsgSize
	if opt := query.IsEdns0(); opt != nil {
		size = int(opt.UDPSize())
	}

	reply.Truncate(size)

	raw, err := reply.Pack()
	if err != nil {
		logger.Errorf("packing reply: %v", err)
		return nil
	}

	return raw
}
